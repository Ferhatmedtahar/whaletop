package docker

import (
	"archive/tar"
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
		host = os.Getenv("CONTAINER_HOST")
	}
	if host == "" {
		sock := findSocket()
		host = "unix://" + sock
		if strings.Contains(sock, "podman") {
			os.Setenv("DOCKER_HOST", host)
		}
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
		filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "podman", "podman.sock"),
		"/run/podman/podman.sock",
		filepath.Join(home, ".local", "share", "containers", "podman", "machine", "podman.sock"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if m, _ := filepath.Glob(filepath.Join(home, ".local", "share", "containers", "podman", "machine", "*", "podman.sock")); len(m) > 0 {
		return m[0]
	}
	return "/var/run/docker.sock"
}

// CLI is the command used for compose and exec: docker, or podman when only it is installed.
func CLI() string {
	if _, err := exec.LookPath("docker"); err != nil {
		if _, err := exec.LookPath("podman"); err == nil {
			return "podman"
		}
	}
	return "docker"
}

func isHash(s string) bool {
	s = strings.TrimPrefix(s, "sha256:")
	if len(s) < 12 {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return true
}

// ShortImage drops the registry prefix Podman adds to Docker Hub images.
func ShortImage(s string) string {
	for _, p := range []string{"docker.io/library/", "docker.io/"} {
		if strings.HasPrefix(s, p) {
			return s[len(p):]
		}
	}
	return s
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
	ImageID string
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
		Networks map[string]struct{ IPAddress string }
	}
	Mounts []struct {
		Type        string
		Name        string
		Source      string
		Destination string
		RW          bool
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

	var imgs []struct {
		ID       string `json:"Id"`
		RepoTags []string
		Size     int64
		Created  int64
	}
	if err := c.get(ctx, "/images/json", nil, &imgs); err == nil {
		for _, i := range imgs {
			for k, t := range i.RepoTags {
				i.RepoTags[k] = ShortImage(t)
			}
			s.Images = append(s.Images, Image{ID: i.ID, Tags: i.RepoTags, Size: uint64(max(0, i.Size)), Created: time.Unix(i.Created, 0)})
		}
		sort.Slice(s.Images, func(i, j int) bool { return s.Images[i].Created.After(s.Images[j].Created) })
	}
	var vols struct{ Volumes []Volume }
	if err := c.get(ctx, "/volumes", nil, &vols); err == nil {
		s.Volumes = vols.Volumes
		sort.Slice(s.Volumes, func(i, j int) bool { return s.Volumes[i].Name < s.Volumes[j].Name })
	}
	var nets []struct {
		Name, ID, Driver, Scope string
		Internal                bool
		IPAM                    struct {
			Config []struct{ Subnet, Gateway string }
		}
	}
	if err := c.get(ctx, "/networks", nil, &nets); err == nil {
		for _, n := range nets {
			nw := Network{ID: n.ID, Name: n.Name, Driver: n.Driver, Scope: n.Scope, Internal: n.Internal}
			if len(n.IPAM.Config) > 0 {
				nw.Subnet, nw.Gateway = n.IPAM.Config[0].Subnet, n.IPAM.Config[0].Gateway
			}
			s.Networks = append(s.Networks, nw)
		}
		sort.Slice(s.Networks, func(i, j int) bool { return s.Networks[i].Name < s.Networks[j].Name })
	}
	return s, nil
}

func toContainer(r apiContainer) Container {
	ct := Container{
		ID:      r.ID,
		Image:   ShortImage(r.Image),
		ImageID: r.ImageID,
		IPs:     map[string]string{},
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
		s := fmt.Sprintf("%d→%d", p.PublicPort, p.PrivatePort)
		if p.PublicPort == 0 {
			s = fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		if p.PublicPort == 0 {
			ct.Exposed = append(ct.Exposed, s)
		} else {
			ct.Ports = append(ct.Ports, s)
		}
	}
	for n, ep := range r.NetworkSettings.Networks {
		ct.Networks = append(ct.Networks, n)
		ct.IPs[n] = ep.IPAddress
	}
	sort.Strings(ct.Networks)
	for _, m := range r.Mounts {
		ct.Mounts = append(ct.Mounts, Mount{Type: m.Type, Name: m.Name, Source: m.Source, Dest: m.Destination, RW: m.RW})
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
	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "tail": {fmt.Sprint(tail)}, "timestamps": {"1"}}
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

// Events streams container and image events until ctx is done,
// starting with the ones from the last 24 hours.
func (c *Client) Events(ctx context.Context) <-chan Event {
	out := make(chan Event, 256)
	go func() {
		defer close(out)
		since := time.Now().Add(-24 * time.Hour)
		for ctx.Err() == nil {
			_ = c.readEvents(ctx, out, &since)
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return out
}

func (c *Client) readEvents(ctx context.Context, out chan<- Event, since *time.Time) error {
	q := c.filters(map[string][]string{"type": {"container", "image"}})
	q.Set("since", fmt.Sprintf("%d.%09d", since.Unix(), since.Nanosecond()+1))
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
		*since = ev.Time
		if ev.Attrs != nil {
			ev.Name = ev.Attrs["name"]
		}
		if ev.Type == "image" {
			if ev.Name != "" && isHash(ev.ID) {
				ev.ID = ev.Name
			}
			ev.ID = ShortImage(ev.ID)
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
			return errors.New("whaletop doesn't know where " + p.Name + "'s compose file is")
		}
		args = append(args, "up", "-d")
	case "down", "restart":
		args = append(args, action)
	default:
		return fmt.Errorf("unknown compose action %q", action)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, CLI(), args...)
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

// Inspect reads the details of one container, including its base system.
func (c *Client) Inspect(ctx context.Context, id string) (Details, error) {
	var r struct {
		Image        string
		RestartCount int
		State        struct {
			Pid       int
			StartedAt time.Time
			OOMKilled bool
		}
		Config struct {
			Cmd, Entrypoint []string
			Image           string
		}
	}
	if err := c.get(ctx, "/containers/"+id+"/json", nil, &r); err != nil {
		return Details{}, err
	}
	d := Details{Pid: r.State.Pid, Started: r.State.StartedAt, Restarts: r.RestartCount, OOM: r.State.OOMKilled}
	d.Cmd = strings.Join(append(r.Config.Entrypoint, r.Config.Cmd...), " ")
	var im struct {
		Os, Architecture, Variant string
	}
	if err := c.get(ctx, "/images/"+r.Image+"/json", nil, &im); err == nil && im.Os != "" {
		d.Platform = im.Os + "/" + im.Architecture
		if im.Variant != "" {
			d.Platform += "/" + im.Variant
		}
	}
	d.OS = c.osRelease(ctx, id)
	if d.OS == "" {
		d.OS = GuessOS(r.Config.Image)
	}
	return d, nil
}

func (c *Client) osRelease(ctx context.Context, id string) string {
	for _, path := range []string{"/etc/os-release", "/usr/lib/os-release"} {
		q := url.Values{"path": {path}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/containers/"+id+"/archive?"+q.Encode(), nil)
		if err != nil {
			return ""
		}
		res, err := c.http.Do(req)
		if err != nil {
			return ""
		}
		name := prettyName(res)
		res.Body.Close()
		if name != "" {
			return name
		}
	}
	return ""
}

func prettyName(res *http.Response) string {
	if res.StatusCode >= 300 {
		return ""
	}
	tr := tar.NewReader(io.LimitReader(res.Body, 1<<20))
	h, err := tr.Next()
	if err != nil || h.Typeflag != tar.TypeReg {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(tr, 64<<10))
	return parseOSRelease(string(body))
}

func parseOSRelease(s string) string {
	vals := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if ok {
			vals[k] = strings.Trim(v, `"'`)
		}
	}
	if v := vals["PRETTY_NAME"]; v != "" {
		return v
	}
	return strings.TrimSpace(vals["NAME"] + " " + vals["VERSION_ID"])
}

func (c *Client) send(ctx context.Context, method, path string, q url.Values, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	res, err := c.stream.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return apiError(res)
	}
	if out != nil {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

// Remove deletes a container, image, network or volume.
func (c *Client) Remove(ctx context.Context, kind, id string) error {
	q := url.Values{}
	path := map[string]string{"container": "/containers/", "image": "/images/", "network": "/networks/", "volume": "/volumes/"}[kind]
	if path == "" {
		return fmt.Errorf("can't remove a %s", kind)
	}
	if kind == "container" {
		q.Set("force", "1")
	}
	return c.send(ctx, http.MethodDelete, path+url.PathEscape(id), q, nil)
}

// Prune removes what nothing uses: stopped containers, dangling images, unused networks or volumes.
func (c *Client) Prune(ctx context.Context, kind string) (PruneResult, error) {
	var q url.Values
	switch kind {
	case "container", "network", "volume":
		q = c.filters(nil)
	case "image":
		q = c.filters(map[string][]string{"dangling": {"true"}})
		if c.project != "" {
			q = url.Values{}
		}
	default:
		return PruneResult{}, fmt.Errorf("can't prune %s", kind)
	}
	var out map[string]json.RawMessage
	if err := c.send(ctx, http.MethodPost, "/"+kind+"s/prune", q, &out); err != nil {
		return PruneResult{}, err
	}
	return pruneResult(out), nil
}

func pruneResult(out map[string]json.RawMessage) PruneResult {
	var r PruneResult
	_ = json.Unmarshal(out["SpaceReclaimed"], &r.Space)
	for _, k := range []string{"ContainersDeleted", "NetworksDeleted", "VolumesDeleted"} {
		var list []string
		if json.Unmarshal(out[k], &list) == nil {
			r.Count += len(list)
		}
	}
	var imgs []struct{ Deleted string }
	if json.Unmarshal(out["ImagesDeleted"], &imgs) == nil {
		for _, i := range imgs {
			if i.Deleted != "" {
				r.Count++
			}
		}
	}
	return r
}

// DiskUsage reads docker system df. It can take a few seconds on big setups.
func (c *Client) DiskUsage(ctx context.Context) (Disk, error) {
	var r struct {
		LayersSize int64
		Images     []struct{ Size, SharedSize int64 }
		Containers []struct {
			ID     string `json:"Id"`
			SizeRw int64
		}
		Volumes []struct {
			Name      string
			UsageData struct{ Size int64 }
		}
		BuildCache []struct{ Size int64 }
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := c.send(ctx, http.MethodGet, "/system/df", nil, &r); err != nil {
		return Disk{}, err
	}
	d := Disk{Images: uint64(max(0, r.LayersSize)), Volumes: map[string]int64{}, Containers: map[string]uint64{}}
	if r.LayersSize == 0 {
		for _, im := range r.Images {
			d.Images += uint64(max(0, im.Size-im.SharedSize))
		}
	}
	for _, ct := range r.Containers {
		d.Containers[ct.ID] = uint64(max(0, ct.SizeRw))
	}
	for _, v := range r.Volumes {
		d.Volumes[v.Name] = v.UsageData.Size
	}
	for _, b := range r.BuildCache {
		d.BuildCache += uint64(max(0, b.Size))
	}
	return d, nil
}
