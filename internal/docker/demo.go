package docker

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// Demo is a fake Docker that plays a short story on a loop.
type Demo struct {
	mu     sync.Mutex
	start  time.Time
	ctrs   []Container
	images int
	events chan Event
	logs   map[string][]string
}

var demoLines = map[string][]string{
	"web":    {"GET / 200 2ms", "GET /products 200 3ms", "GET /assets/app.js 304 1ms"},
	"api":    {"GET /api/products 200 14ms", "POST /api/cart 201 22ms", "GET /api/me 200 9ms"},
	"db":     {"checkpoint complete: wrote 12 buffers", "connection authorized: user=shop", "automatic vacuum of table cart_items"},
	"cache":  {"DB saved on disk", "1 changes in 60 seconds. Saving...", "Background saving terminated with success"},
	"worker": {"job email.receipt done in 120ms", "job stock.sync done in 340ms"},
}

func NewDemo() *Demo {
	now := time.Now()
	mk := func(svc, image string, nets, vols, ports []string, ago time.Duration) Container {
		return Container{
			ID: "demo-" + svc, Name: "shopfront-" + svc + "-1", Service: svc, Project: "shopfront",
			Image: image, State: Running, Status: "Up", Created: now.Add(-ago),
			Networks: nets, Volumes: vols, Ports: ports,
		}
	}
	d := &Demo{
		start:  now,
		images: 6,
		events: make(chan Event, 32),
		logs:   map[string][]string{},
		ctrs: []Container{
			mk("db", "postgres:17", []string{"shopfront_data"}, []string{"shopfront_pgdata"}, []string{"5432→5432"}, 2*time.Hour+15*time.Minute),
			mk("cache", "redis:7.4", []string{"shopfront_data"}, []string{"shopfront_redisdata"}, []string{"6379→6379"}, 2*time.Hour+14*time.Minute),
			mk("api", "shopfront-api:dev", []string{"shopfront_app", "shopfront_data"}, nil, []string{"3000→3000"}, 2*time.Hour+13*time.Minute),
			mk("web", "nginx:1.27-alpine", []string{"shopfront_app"}, nil, []string{"8080→80"}, 2*time.Hour+12*time.Minute),
		},
	}
	return d
}

func (d *Demo) find(id string) *Container {
	for i := range d.ctrs {
		if d.ctrs[i].ID == id || d.ctrs[i].Service == id {
			return &d.ctrs[i]
		}
	}
	return nil
}

func (d *Demo) Snapshot(context.Context) (Snapshot, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return Snapshot{
		Containers: append([]Container(nil), d.ctrs...),
		Images:     d.images,
		Volumes:    []Volume{{Name: "shopfront_pgdata", Driver: "local"}, {Name: "shopfront_redisdata", Driver: "local"}},
		Networks:   []Network{{Name: "shopfront_app", Driver: "bridge"}, {Name: "shopfront_data", Driver: "bridge"}},
	}, nil
}

func (d *Demo) Stats(_ context.Context, id string) (Usage, error) {
	base := map[string]Usage{
		"demo-web": {0.3, 12 << 20}, "demo-api": {2.1, 148 << 20}, "demo-db": {1.2, 84 << 20},
		"demo-cache": {0.4, 9 << 20}, "demo-worker": {0.8, 61 << 20},
	}[id]
	base.CPU *= 0.8 + rand.Float64()*0.4
	return base, nil
}

func (d *Demo) Logs(_ context.Context, id string, tail int) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l := d.logs[id]
	if c := d.find(id); c != nil && len(l) == 0 {
		l = demoLines[c.Service]
	}
	if len(l) > tail {
		l = l[len(l)-tail:]
	}
	return append([]string(nil), l...), nil
}

func (d *Demo) Do(_ context.Context, action, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.find(id)
	if c == nil {
		return fmt.Errorf("no such container %s", id)
	}
	switch action {
	case "stop":
		d.set(c, Stopped, 0, "die", "stop")
	case "start":
		d.set(c, Running, 0, "start")
	case "restart":
		d.set(c, Restarting, 0, "kill", "die")
		go func() {
			time.Sleep(2 * time.Second)
			d.mu.Lock()
			defer d.mu.Unlock()
			if c := d.find(id); c != nil {
				d.set(c, Running, 0, "start", "restart")
			}
		}()
	}
	return nil
}

func (d *Demo) set(c *Container, st State, code int, actions ...string) {
	c.State, c.ExitCode = st, code
	switch st {
	case Running:
		c.Status, c.Created = "Up", time.Now()
		d.log(c, "ready", "database system is ready to accept connections")
	case Crashed:
		c.Status = fmt.Sprintf("Exited (%d)", code)
		d.log(c, "out of memory: killed process 1 (postgres)")
	case Stopped:
		c.Status = "Exited (0)"
	case Restarting:
		c.Status = "Restarting"
	}
	for _, a := range actions {
		d.emit(Event{Type: "container", Action: a, ID: c.ID, Name: c.Name, Attrs: map[string]string{"exitCode": fmt.Sprint(code)}})
	}
}

func (d *Demo) log(c *Container, lines ...string) {
	if c.Service != "db" && len(lines) > 1 {
		lines = lines[:1]
	}
	d.logs[c.ID] = append(d.logs[c.ID], lines...)
}

func (d *Demo) emit(e Event) {
	e.Time = time.Now()
	select {
	case d.events <- e:
	default:
	}
}

func (d *Demo) Events(ctx context.Context) <-chan Event {
	go d.play(ctx)
	return d.events
}

func (d *Demo) play(ctx context.Context) {
	steps := []struct {
		at time.Duration
		fn func()
	}{
		{5 * time.Second, d.addWorker},
		{12 * time.Second, d.pull},
		{20 * time.Second, func() { d.crash("db", 137) }},
		{27 * time.Second, func() { _ = d.Do(ctx, "restart", "db") }},
		{34 * time.Second, func() { _ = d.Do(ctx, "stop", "cache") }},
		{40 * time.Second, func() { _ = d.Do(ctx, "start", "cache") }},
		{70 * time.Second, d.reset},
	}
	for {
		start := time.Now()
		for _, s := range steps {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(start.Add(s.at))):
				s.fn()
			}
		}
	}
}

func (d *Demo) addWorker() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.find("worker") != nil {
		return
	}
	d.ctrs = append(d.ctrs, Container{
		ID: "demo-worker", Name: "shopfront-worker-1", Service: "worker", Project: "shopfront",
		Image: "shopfront-worker:dev", Networks: []string{"shopfront_data"}, Created: time.Now(),
	})
	c := &d.ctrs[len(d.ctrs)-1]
	d.emit(Event{Type: "container", Action: "create", ID: c.ID, Name: c.Name})
	d.set(c, Running, 0, "start")
}

func (d *Demo) pull() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.images++
	d.emit(Event{Type: "image", Action: "pull", ID: "node:22-alpine", Name: "node:22-alpine"})
}

func (d *Demo) crash(id string, code int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c := d.find(id); c != nil && c.State == Running {
		d.set(c, Crashed, code, "oom", "die")
	}
}

func (d *Demo) reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := len(d.ctrs) - 1; i >= 0; i-- {
		if d.ctrs[i].Service == "worker" {
			d.emit(Event{Type: "container", Action: "destroy", ID: d.ctrs[i].ID, Name: d.ctrs[i].Name})
			d.ctrs = append(d.ctrs[:i], d.ctrs[i+1:]...)
		}
	}
	d.images = 6
}
