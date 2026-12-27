package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
)

func TestStopIsNotACrash(t *testing.T) {
	at := time.Now()
	ev := func(action, code string) docker.Event {
		at = at.Add(50 * time.Millisecond)
		return docker.Event{Type: "container", Action: action, ID: "c1", Name: "worker", Attrs: map[string]string{"exitCode": code}, Time: at}
	}
	cases := []struct {
		name  string
		seq   []string
		crash bool
	}{
		{"docker stop", []string{"kill", "die:137", "stop"}, false},
		{"docker restart", []string{"kill", "die:137", "stop", "start", "restart"}, false},
		{"podman stop", []string{"stop", "die:137", "cleanup"}, false},
		{"podman restart", []string{"restart", "die:137", "init", "start"}, false},
		{"real crash", []string{"die:2"}, true},
		{"crash after docker restart", []string{"kill", "die:137", "stop", "start", "restart", "die:137"}, true},
	}
	for _, c := range cases {
		m := New(context.Background(), docker.NewDemo(), Options{Demo: true})
		m.started = time.Time{}
		for _, a := range c.seq {
			name, code, _ := strings.Cut(a, ":")
			m.onEvent(ev(name, code))
		}
		got := strings.Contains(m.note, "crashed")
		if got != c.crash {
			t.Errorf("%s: crash=%v, want %v (note %q)", c.name, got, c.crash, m.note)
		}
		h := hist{}
		for _, x := range m.history {
			if x.crash {
				h = x
			}
		}
		if h.crash != c.crash {
			t.Errorf("%s: history crash=%v, want %v", c.name, h.crash, c.crash)
		}
	}
}
