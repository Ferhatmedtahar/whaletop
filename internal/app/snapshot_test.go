package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
)

// Set WHALETOP_SNAPSHOT to a folder to write a few rendered frames there.
func TestSnapshots(t *testing.T) {
	dir := os.Getenv("WHALETOP_SNAPSHOT")
	m := New(context.Background(), docker.NewDemo(), Options{Demo: true})
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 36})
	s, _ := m.src.Snapshot(context.Background())
	m.Update(snapMsg{s: s})
	m.Update(m.fetchStats()())
	step := func(sec float64) {
		for i := 0; i < int(sec*fps); i++ {
			m.last = m.last.Add(-time.Second / fps)
			m.Update(tickMsg(time.Now()))
		}
	}
	save := func(name string) {
		out := m.Render().String()
		if dir != "" {
			if err := os.WriteFile(filepath.Join(dir, name+".ans"), []byte(out), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	step(1.2)
	save("calm")

	db := m.snap.Containers[0]
	m.onEvent(docker.Event{Type: "container", Action: "die", ID: db.ID, Attrs: map[string]string{"exitCode": "137"}})
	m.snap.Containers[0].State, m.snap.Containers[0].ExitCode = docker.Crashed, 137
	step(1.4)
	save("crash")

	m.mouse = [2]int{40, 10}
	m.Render()
	for _, r := range m.regions {
		if r.kind == "box" && r.id == db.ID {
			m.mouse = [2]int{r.x0 + 3, r.y0}
			m.hover = &r
			break
		}
	}
	save("hover")
	m.hover = nil

	m.Update(logsMsg{db.ID, []string{"checkpoint complete", "out of memory: killed process 1 (postgres)"}})
	m.panel = db.ID
	m.Update(logsMsg{db.ID, []string{"checkpoint complete", "out of memory: killed process 1 (postgres)"}})
	save("panel")
	m.panel = ""

	m.snap.Containers[0].State = docker.Running
	m.snap.Containers = append(m.snap.Containers, docker.Container{ID: "demo-worker", Name: "shopfront-worker-1", Service: "worker", Image: "shopfront-worker:dev", State: docker.Running, Status: "Up 2 seconds", Networks: []string{"shopfront_data"}})
	step(0.5)
	save("arrive")
	step(1.5)
	m.scene.Wave()
	step(0.5)
	save("wave")

	m.opts.Demo = false
	m.active = time.Now().Add(-time.Hour)
	step(3)
	save("nap")

	m.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	save("mini")

	m.Update(tea.WindowSizeMsg{Width: 110, Height: 36})
	m.onKey("D")
	save("confirm")
	m.onKey("n")
	m.onKey("tab")
	step(1)
	save("blog")
}

// Set WHALETOP_FRAMES to a folder to write a short animation, one frame per file.
func TestFrames(t *testing.T) {
	dir := os.Getenv("WHALETOP_FRAMES")
	if dir == "" {
		t.Skip("WHALETOP_FRAMES not set")
	}
	m := New(context.Background(), docker.NewDemo(), Options{Demo: true})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	s, _ := m.src.Snapshot(context.Background())
	m.Update(snapMsg{s: s})
	m.Update(m.fetchStats()())
	n := 0
	run := func(sec float64) {
		for i := 0; i < int(sec*fps); i++ {
			m.last = m.last.Add(-time.Second / fps)
			m.Update(tickMsg(time.Now()))
			if i%2 == 0 {
				n++
				name := filepath.Join(dir, fmt.Sprintf("%03d.ans", n))
				if err := os.WriteFile(name, []byte(m.Render().String()), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	run(2.5)
	m.onEvent(docker.Event{Type: "container", Action: "create", ID: "demo-worker"})
	m.snap.Containers = append(m.snap.Containers, docker.Container{ID: "demo-worker", Name: "shopfront-worker-1", Service: "worker", Image: "shopfront-worker:dev", State: docker.Running, Status: "Up 1 second", Networks: []string{"shopfront_data"}})
	run(3)
	db := m.snap.Containers[0]
	m.onEvent(docker.Event{Type: "container", Action: "die", ID: db.ID, Attrs: map[string]string{"exitCode": "137"}})
	m.snap.Containers[0].State, m.snap.Containers[0].ExitCode = docker.Crashed, 137
	run(3.5)
	m.snap.Containers[0].State = docker.Running
	m.onEvent(docker.Event{Type: "container", Action: "start", ID: db.ID})
	run(2.5)
	m.scene.Wave()
	run(2)
	m.onKey("tab")
	run(2)
}
