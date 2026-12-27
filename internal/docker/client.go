package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Client talks to the Docker Engine API directly, without the docker CLI.
type Client struct {
	http    *http.Client
	stream  *http.Client
	base    string
	project string
}

func NewClient(project string) (*Client, error) {
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		host = "unix://" + findSocket()
	}
	u, err := url.Parse(host)
	if err != nil {
		return nil, fmt.Errorf("bad DOCKER_HOST: %w", err)
	}
	tr := &http.Transport{}
	base := "http://docker"
	switch u.Scheme {
	case "unix":
		path := u.Path
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		}
	case "tcp", "http":
		base = "http://" + u.Host
	default:
		return nil, fmt.Errorf("unsupported DOCKER_HOST scheme %q", u.Scheme)
	}
	return &Client{
		http:    &http.Client{Transport: tr, Timeout: 10 * time.Second},
		stream:  &http.Client{Transport: tr},
		base:    base + "/v1.41",
		project: project,
	}, nil
}

func findSocket() string {
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		"/var/run/docker.sock",
		filepath.Join(home, ".docker", "run", "docker.sock"),
		filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "docker.sock"),
		filepath.Join(home, ".colima", "default", "docker.sock"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "/var/run/docker.sock"
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return apiError(res)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func apiError(res *http.Response) error {
	var e struct{ Message string }
	_ = json.NewDecoder(res.Body).Decode(&e)
	if e.Message == "" {
		e.Message = res.Status
	}
	return errors.New(e.Message)
}

func (c *Client) filters(extra map[string][]string) url.Values {
	f := map[string][]string{}
	for k, v := range extra {
		f[k] = v
	}
	if c.project != "" {
		f["label"] = append(f["label"], "com.docker.compose.project="+c.project)
	}
	q := url.Values{}
	if len(f) > 0 {
		b, _ := json.Marshal(f)
		q.Set("filters", string(b))
	}
	return q
}

type apiContainer struct {
	ID      string `json:"Id"`
	Names   []string
	Image   string
	State   string
	Status  string
	Created int64
	Labels  map[string]string
	Ports   []struct {
		PrivatePort int
		PublicPort  int
		Type        string
	}
	NetworkSettings struct {
		Networks map[string]struct{}
	}
	Mounts []struct {
		Type string
		Name string
	}
}

func (c *Client) Snapshot(ctx context.Context) (Snapshot, error) {
	var s Snapshot
	q := c.filters(nil)
	q.Set("all", "1")
	var raw []apiContainer
	if err := c.get(ctx, "/containers/json", q, &raw); err != nil {
		return s, err
	}
	for _, r := range raw {
		s.Containers = append(s.Containers, toContainer(r))
	}
	sort.Slice(s.Containers, func(i, j int) bool { return s.Containers[i].Created.Before(s.Containers[j].Created) })

	var imgs []json.RawMessage
	if err := c.get(ctx, "/images/json", nil, &imgs); err == nil {
		s.Images = len(imgs)
	}
	var vols struct{ Volumes []Volume }
	if err := c.get(ctx, "/volumes", nil, &vols); err == nil {
		s.Volumes = vols.Volumes
	}
	var nets []Network
	if err := c.get(ctx, "/networks", nil, &nets); err == nil {
		s.Networks = nets
	}
	return s, nil
}

func toContainer(r apiContainer) Container {
	ct := Container{
		ID:      r.ID,
		Image:   r.Image,
		Status:  r.Status,
		Created: time.Unix(r.Created, 0),
		Service: r.Labels["com.docker.compose.service"],
		Project: r.Labels["com.docker.compose.project"],
		Dir:     r.Labels["com.docker.compose.project.working_dir"],
	}
	if f := r.Labels["com.docker.compose.project.config_files"]; f != "" {
		ct.Files = strings.Split(f, ",")
	}
	if len(r.Names) > 0 {
		ct.Name = strings.TrimPrefix(r.Names[0], "/")
	}
	ct.State, ct.ExitCode = parseState(r.State, r.Status)
	seen := map[string]bool{}
	for _, p := range r.Ports {
		if p.PublicPort == 0 {
			continue
		}
		s := fmt.Sprintf("%d→%d", p.PublicPort, p.PrivatePort)
		if !seen[s] {
			seen[s] = true
			ct.Ports = append(ct.Ports, s)
		}
	}
	for n := range r.NetworkSettings.Networks {
		ct.Networks = append(ct.Networks, n)
	}
	sort.Strings(ct.Networks)
	for _, m := range r.Mounts {
		if m.Type == "volume" && m.Name != "" {
			ct.Volumes = append(ct.Volumes, m.Name)
		}
	}
	return ct
}

func (c *Client) Stats(ctx context.Context, id string) (Usage, error) {
	var s struct {
		CPUStats    cpuStats `json:"cpu_stats"`
		PreCPUStats cpuStats `json:"precpu_stats"`
		MemoryStats struct {
			Usage uint64
			Stats map[string]uint64
		} `json:"memory_stats"`
	}
	q := url.Values{"stream": {"false"}}
	if err := c.get(ctx, "/containers/"+id+"/stats", q, &s); err != nil {
		return Usage{}, err
	}
	var u Usage
	cpu := float64(s.CPUStats.Usage.Total - s.PreCPUStats.Usage.Total)
	sys := float64(s.CPUStats.System - s.PreCPUStats.System)
	if sys > 0 && cpu > 0 {
		n := s.CPUStats.Online
		if n == 0 {
			n = 1
		}
		u.CPU = cpu / sys * float64(n) * 100
	}
	u.Mem = s.MemoryStats.Usage - s.MemoryStats.Stats["inactive_file"]
	if s.MemoryStats.Stats["inactive_file"] > s.MemoryStats.Usage {
		u.Mem = s.MemoryStats.Usage
	}
	return u, nil
}

type cpuStats struct {
	Usage struct {
		Total uint64 `json:"total_usage"`
	} `json:"cpu_usage"`
	System uint64 `json:"system_cpu_usage"`
	Online uint64 `json:"online_cpus"`
}

func (c *Client) Logs(ctx context.Context, id string, tail int) ([]string, error) {
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "tail": {fmt.Sprint(tail)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/containers/"+id+"/logs?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil, apiError(res)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return splitLogs(body), nil
}

// splitLogs handles both raw (tty) logs and the 8-byte framed stream.
func splitLogs(b []byte) []string {
	var text []byte
	if len(b) >= 8 && b[0] <= 2 && b[1] == 0 && b[2] == 0 && b[3] == 0 {
		for len(b) >= 8 {
			n := int(binary.BigEndian.Uint32(b[4:8]))
			b = b[8:]
			if n > len(b) {
				n = len(b)
			}
			text = append(text, b[:n]...)
			b = b[n:]
		}
	} else {
		text = b
	}
	var out []string
	for _, l := range strings.Split(strings.TrimRight(string(text), "\n"), "\n") {
		l = strings.TrimRight(l, "\r")
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (c *Client) Do(ctx context.Context, action, id string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/containers/"+id+"/"+action, nil)
	if err != nil {
		return err
	}
	res, err := c.stream.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode != http.StatusNotModified {
		return apiError(res)
	}
	return nil
}

// Events streams container and image events until ctx is done.
func (c *Client) Events(ctx context.Context) <-chan Event {
	out := make(chan Event, 32)
	go func() {
		defer close(out)
		for ctx.Err() == nil {
			_ = c.readEvents(ctx, out)
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return out
}

func (c *Client) readEvents(ctx context.Context, out chan<- Event) error {
	q := c.filters(map[string][]string{"type": {"container", "image"}})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/events?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.stream.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(bufio.NewReader(res.Body))
	for {
		var e struct {
			Type   string
			Action string
			Actor  struct {
				ID         string
				Attributes map[string]string
			}
			TimeNano int64 `json:"timeNano"`
		}
		if err := dec.Decode(&e); err != nil {
			return err
		}
		ev := Event{Type: e.Type, Action: e.Action, ID: e.Actor.ID, Attrs: e.Actor.Attributes, Time: time.Unix(0, e.TimeNano)}
		if ev.Attrs != nil {
			ev.Name = ev.Attrs["name"]
		}
		if i := strings.Index(ev.Action, ": "); i > 0 {
			if ev.Attrs == nil {
				ev.Attrs = map[string]string{}
			}
			ev.Attrs["detail"] = ev.Action[i+2:]
			ev.Action = ev.Action[:i]
		}
		select {
		case out <- ev:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Compose runs a docker compose command for a whole project.
func (c *Client) Compose(ctx context.Context, p Project, action string) error {
	args := []string{"compose", "-p", p.Name}
	for _, f := range p.Files {
		args = append(args, "-f", f)
	}
	switch action {
	case "up":
		if len(p.Files) == 0 {
			return errors.New("pip doesn't know where " + p.Name + "'s compose file is")
		}
		args = append(args, "up", "-d")
	case "down", "restart":
		args = append(args, action)
	default:
		return fmt.Errorf("unknown compose action %q", action)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	if p.Dir != "" {
		if _, err := os.Stat(p.Dir); err == nil {
			cmd.Dir = p.Dir
		}
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if last := lines[len(lines)-1]; last != "" {
			return errors.New(last)
		}
		return err
	}
	return nil
}
