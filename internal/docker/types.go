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
	State    State
	ExitCode int
	Status   string
	Created  time.Time
	Ports    []string
	Networks []string
	Volumes  []string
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

type Volume struct {
	Name   string
	Driver string
}

type Network struct {
	Name   string
	Driver string
}

type Snapshot struct {
	Containers []Container
	Images     int
	Volumes    []Volume
	Networks   []Network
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
