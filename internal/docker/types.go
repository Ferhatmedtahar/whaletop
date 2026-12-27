package docker

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

type State int

const (
	Running State = iota
	Unhealthy
	Restarting
	Paused
	Stopped
	Crashed
	Created
)

func (s State) String() string {
	return [...]string{"running", "unhealthy", "restarting", "paused", "stopped", "crashed", "created"}[s]
}

type Container struct {
	ID       string
	Name     string
	Service  string
	Project  string
	Image    string
	ImageID  string
	State    State
	ExitCode int
	Status   string
	Created  time.Time
	Ports    []string
	Exposed  []string
	Networks []string
	IPs      map[string]string
	Volumes  []string
	Mounts   []Mount
	Dir      string
	Files    []string
}

// Label is the short name shown on screen.
func (c Container) Label() string {
	if c.Service != "" {
		return c.Service
	}
	return c.Name
}

// Project is a docker compose project, rebuilt from its containers' labels.
type Project struct {
	Name  string
	Dir   string
	Files []string
}

func (c Container) ProjectInfo() Project {
	return Project{Name: c.Project, Dir: c.Dir, Files: c.Files}
}

// Mount is a volume or a host folder mounted into a container.
type Mount struct {
	Type   string
	Name   string
	Source string
	Dest   string
	RW     bool
}

type Volume struct {
	Name       string
	Driver     string
	Mountpoint string
}

type Network struct {
	ID       string
	Name     string
	Driver   string
	Scope    string
	Subnet   string
	Gateway  string
	Internal bool
}

// BuiltIn reports whether Docker made this network itself.
func (n Network) BuiltIn() bool {
	return n.Name == "bridge" || n.Name == "host" || n.Name == "none"
}

type Image struct {
	ID      string
	Tags    []string
	Size    uint64
	Created time.Time
}

func (i Image) Name() string {
	for _, t := range i.Tags {
		if t != "<none>:<none>" {
			return t
		}
	}
	return "<none>"
}

func (i Image) Dangling() bool { return i.Name() == "<none>" }

func (i Image) Short() string {
	id := strings.TrimPrefix(i.ID, "sha256:")
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// Details is what Whaletop reads about one container when you open it.
type Details struct {
	OOM      bool
	Pid      int
	Started  time.Time
	Restarts int
	Cmd      string
	Platform string
	OS       string
}

// Disk is what docker system df reports.
type Disk struct {
	Images     uint64
	BuildCache uint64
	Volumes    map[string]int64
	Containers map[string]uint64
}

// SplitStamp separates the timestamp docker adds to a log line.
func SplitStamp(line string) (time.Time, string) {
	if i := strings.IndexByte(line, ' '); i > 19 {
		if t, err := time.Parse(time.RFC3339Nano, line[:i]); err == nil {
			return t, line[i+1:]
		}
	}
	return time.Time{}, line
}

type PruneResult struct {
	Count int
	Space uint64
}

type Snapshot struct {
	Containers []Container
	Images     []Image
	Volumes    []Volume
	Networks   []Network
}

// GuessOS reads the base system from an image name when nothing better is known.
func GuessOS(image string) string {
	image = strings.ToLower(image)
	for _, h := range [][2]string{
		{"alpine", "Alpine Linux"}, {"bookworm", "Debian 12"}, {"bullseye", "Debian 11"}, {"trixie", "Debian 13"},
		{"noble", "Ubuntu 24.04"}, {"jammy", "Ubuntu 22.04"}, {"focal", "Ubuntu 20.04"},
		{"distroless", "distroless"}, {"ubi", "Red Hat UBI"}, {"slim", "Debian (slim)"},
	} {
		if strings.Contains(image, h[0]) {
			return h[1]
		}
	}
	return ""
}

// Ago says how long ago t was, in a few characters.
func Ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m ago"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d.Hours())) + "h ago"
	case d < 60*24*time.Hour:
		return strconv.Itoa(int(d.Hours()/24)) + "d ago"
	}
	return strconv.Itoa(int(d.Hours()/24/30)) + "mo ago"
}

type Usage struct {
	CPU float64
	Mem uint64
}

type Event struct {
	Type   string
	Action string
	ID     string
	Name   string
	Attrs  map[string]string
	Time   time.Time
}

var exitRe = regexp.MustCompile(`Exited \((\d+)\)`)

func parseState(state, status string) (State, int) {
	switch state {
	case "running":
		if strings.Contains(status, "(unhealthy)") {
			return Unhealthy, 0
		}
		return Running, 0
	case "restarting":
		return Restarting, 0
	case "paused":
		return Paused, 0
	case "created":
		return Created, 0
	}
	code := 0
	if m := exitRe.FindStringSubmatch(status); m != nil {
		code, _ = strconv.Atoi(m[1])
	}
	if code != 0 && code != 143 {
		return Crashed, code
	}
	return Stopped, code
}

func FormatBytes(n uint64) string {
	switch {
	case n >= 1<<30:
		return strconv.FormatFloat(float64(n)/(1<<30), 'f', 1, 64) + " GB"
	case n >= 1<<20:
		return strconv.Itoa(int(n>>20)) + " MB"
	case n >= 1<<10:
		return strconv.Itoa(int(n>>10)) + " KB"
	}
	return strconv.Itoa(int(n)) + " B"
}
