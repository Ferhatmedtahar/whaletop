package docker

import (
	"encoding/binary"
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseState(t *testing.T) {
	cases := []struct {
		state, status string
		want          State
		code          int
	}{
		{"running", "Up 2 hours", Running, 0},
		{"running", "Up 5 minutes (unhealthy)", Unhealthy, 0},
		{"exited", "Exited (0) 3 minutes ago", Stopped, 0},
		{"exited", "Exited (137) 3 minutes ago", Crashed, 137},
		{"exited", "Exited (143) 1 minute ago", Stopped, 143},
		{"restarting", "Restarting (1) 2 seconds ago", Restarting, 0},
	}
	for _, c := range cases {
		got, code := parseState(c.state, c.status)
		if got != c.want || code != c.code {
			t.Errorf("%s %q: got %v %d, want %v %d", c.state, c.status, got, code, c.want, c.code)
		}
	}
}

func TestSplitLogs(t *testing.T) {
	frame := func(stream byte, s string) []byte {
		b := make([]byte, 8, 8+len(s))
		b[0] = stream
		binary.BigEndian.PutUint32(b[4:], uint32(len(s)))
		return append(b, s...)
	}
	muxed := append(frame(1, "ready\n"), frame(2, "warning: slow\n")...)
	if got, want := splitLogs(muxed), []string{"ready", "warning: slow"}; !reflect.DeepEqual(got, want) {
		t.Errorf("muxed: got %q, want %q", got, want)
	}
	if got, want := splitLogs([]byte("a\r\nb\n")), []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("raw: got %q, want %q", got, want)
	}
}

func TestDemoCompose(t *testing.T) {
	d := NewDemo()
	ctx := t.Context()
	count := func(project string) int {
		s, _ := d.Snapshot(ctx)
		n := 0
		for _, c := range s.Containers {
			if c.Project == project && c.State == Running {
				n++
			}
		}
		return n
	}
	if err := d.Compose(ctx, Project{Name: "blog"}, "down"); err != nil || count("blog") != 0 {
		t.Fatalf("down: err %v, %d running", err, count("blog"))
	}
	if err := d.Compose(ctx, Project{Name: "blog"}, "up"); err != nil || count("blog") != 2 {
		t.Fatalf("up: err %v, %d running", err, count("blog"))
	}
}

func TestParseOSRelease(t *testing.T) {
	s := "NAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.20.3\nPRETTY_NAME=\"Alpine Linux v3.20\"\n"
	if got := parseOSRelease(s); got != "Alpine Linux v3.20" {
		t.Errorf("got %q", got)
	}
	if got := parseOSRelease("NAME=Debian\nVERSION_ID=12\n"); got != "Debian 12" {
		t.Errorf("got %q", got)
	}
}

func TestPruneResult(t *testing.T) {
	out := map[string]json.RawMessage{
		"ImagesDeleted":  json.RawMessage(`[{"Untagged":"a"},{"Deleted":"sha256:1"},{"Deleted":"sha256:2"}]`),
		"SpaceReclaimed": json.RawMessage(`2048`),
	}
	if r := pruneResult(out); r.Count != 2 || r.Space != 2048 {
		t.Errorf("got %+v", r)
	}
}
