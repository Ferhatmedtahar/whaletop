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
	docked map[string][]Container
}

var demoLines = map[string][]string{
	"web":    {"GET / 200 2ms", "GET /products 200 3ms", "GET /assets/app.js 304 1ms"},
	"api":    {"GET /api/products 200 14ms", "POST /api/cart 201 22ms", "GET /api/me 200 9ms"},
	"db":     {"checkpoint complete: wrote 12 buffers", "connection authorized: user=shop", "automatic vacuum of table cart_items"},
	"cache":  {"DB saved on disk", "1 changes in 60 seconds. Saving...", "Background saving terminated with success"},
	"worker": {"job email.receipt done in 120ms", "job stock.sync done in 340ms"},
	"ghost":  {"GET /blog/ 200 31ms", "GET /blog/hello-world/ 200 18ms"},
	"mysql":  {"ready for connections. Version: '8.4.3'", "InnoDB initialization has ended."},
}

func NewDemo() *Demo {
	now := time.Now()
	mk := func(project, svc, image string, nets, vols, ports []string, ago time.Duration) Container {
		return Container{
			ID: "demo-" + svc, Name: project + "-" + svc + "-1", Service: svc, Project: project,
			Image: image, State: Running, Status: "Up", Created: now.Add(-ago),
			Networks: nets, Volumes: vols, Ports: ports,
			Dir: "/home/you/" + project, Files: []string{"/home/you/" + project + "/compose.yaml"},
		}
	}
	d := &Demo{
		start:  now,
		images: 6,
		events: make(chan Event, 32),
		logs:   map[string][]string{},
		docked: map[string][]Container{},
		ctrs: []Container{
			mk("shopfront", "db", "postgres:17", []string{"shopfront_data"}, []string{"shopfront_pgdata"}, []string{"5432→5432"}, 2*time.Hour+15*time.Minute),
			mk("shopfront", "cache", "redis:7.4", []string{"shopfront_data"}, []string{"shopfront_redisdata"}, []string{"6379→6379"}, 2*time.Hour+14*time.Minute),
			mk("shopfront", "api", "shopfront-api:dev", []string{"shopfront_app", "shopfront_data"}, nil, []string{"3000→3000"}, 2*time.Hour+13*time.Minute),
			mk("shopfront", "web", "nginx:1.27-alpine", []string{"shopfront_app"}, nil, []string{"8080→80"}, 2*time.Hour+12*time.Minute),
			mk("blog", "mysql", "mysql:8.4", []string{"blog_default"}, []string{"blog_mysql"}, nil, 26*time.Hour),
			mk("blog", "ghost", "ghost:5-alpine", []string{"blog_default"}, nil, []string{"2368→2368"}, 26*time.Hour),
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
	cs := append([]Container(nil), d.ctrs...)
	for i := range cs {
		if cs[i].State == Running {
			cs[i].Status = "Up " + human(time.Since(cs[i].Created))
		}
	}
	return Snapshot{
		Containers: cs,
		Images:     d.images,
		Volumes:    []Volume{{Name: "shopfront_pgdata", Driver: "local"}, {Name: "shopfront_redisdata", Driver: "local"}, {Name: "blog_mysql", Driver: "local"}},
		Networks:   []Network{{Name: "shopfront_app", Driver: "bridge"}, {Name: "shopfront_data", Driver: "bridge"}, {Name: "blog_default", Driver: "bridge"}},
	}, nil
}

func (d *Demo) Stats(_ context.Context, id string) (Usage, error) {
	base := map[string]Usage{
		"demo-web": {0.3, 12 << 20}, "demo-api": {2.1, 148 << 20}, "demo-db": {1.2, 84 << 20},
		"demo-cache": {0.4, 9 << 20}, "demo-worker": {0.8, 61 << 20},
		"demo-ghost": {0.6, 190 << 20}, "demo-mysql": {0.9, 410 << 20},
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
		Dir: "/home/you/shopfront", Files: []string{"/home/you/shopfront/compose.yaml"},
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
	for name, cs := range d.docked {
		d.ctrs = append(d.ctrs, cs...)
		delete(d.docked, name)
	}
	d.images = 6
}

func (d *Demo) Compose(_ context.Context, p Project, action string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch action {
	case "up":
		for _, c := range d.docked[p.Name] {
			d.ctrs = append(d.ctrs, c)
			d.emit(Event{Type: "container", Action: "create", ID: c.ID, Name: c.Name})
		}
		delete(d.docked, p.Name)
		for i := range d.ctrs {
			if c := &d.ctrs[i]; c.Project == p.Name && c.State != Running {
				d.set(c, Running, 0, "start")
			}
		}
	case "down":
		keep := d.ctrs[:0]
		for _, c := range d.ctrs {
			if c.Project != p.Name {
				keep = append(keep, c)
				continue
			}
			d.emit(Event{Type: "container", Action: "kill", ID: c.ID, Name: c.Name})
			d.emit(Event{Type: "container", Action: "die", ID: c.ID, Name: c.Name, Attrs: map[string]string{"exitCode": "0"}})
			d.emit(Event{Type: "container", Action: "destroy", ID: c.ID, Name: c.Name})
			d.docked[p.Name] = append(d.docked[p.Name], c)
		}
		d.ctrs = keep
	case "restart":
		for i := range d.ctrs {
			if c := &d.ctrs[i]; c.Project == p.Name {
				d.set(c, Running, 0, "kill", "die", "start", "restart")
			}
		}
	default:
		return fmt.Errorf("unknown compose action %q", action)
	}
	return nil
}

func human(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d seconds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
