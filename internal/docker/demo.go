package docker

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"
	"sync"
	"time"
)

// Demo is a fake Docker that plays a short story on a loop.
type Demo struct {
	mu     sync.Mutex
	start  time.Time
	ctrs   []Container
	images []Image
	vols   []Volume
	nets   []Network
	events chan Event
	logs   map[string][]stamped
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

var demoOS = map[string]string{
	"postgres:17": "Debian GNU/Linux 12 (bookworm)", "redis:7.4": "Debian GNU/Linux 12 (bookworm)",
	"nginx:1.27-alpine": "Alpine Linux v3.20", "shopfront-api:dev": "Alpine Linux v3.20",
	"shopfront-worker:dev": "Alpine Linux v3.20", "mysql:8.4": "Oracle Linux Server 9.5", "ghost:5-alpine": "Alpine Linux v3.20",
}

const mb = 1 << 20

func demoImageID(name string) string {
	h := fnv.New64a()
	h.Write([]byte(name))
	a := h.Sum64()
	h.Write([]byte("whaletop"))
	return fmt.Sprintf("sha256:%016x%016x", a, h.Sum64())
}

func demoVol(name string) Volume {
	return Volume{Name: name, Driver: "local", Mountpoint: "/var/lib/docker/volumes/" + name + "/_data"}
}

func vol(name, dest string) Mount {
	return Mount{Type: "volume", Name: name, Source: "/var/lib/docker/volumes/" + name + "/_data", Dest: dest, RW: true}
}

func NewDemo() *Demo {
	d := &Demo{start: time.Now(), events: make(chan Event, 32), logs: map[string][]stamped{}, docked: map[string][]Container{}}
	d.seed()
	return d
}

func (d *Demo) seed() {
	now := d.start
	mk := func(project, svc, image string, ips map[string]string, mounts []Mount, ports, exposed []string, ago time.Duration) Container {
		c := Container{
			ID: "demo-" + svc, Name: project + "-" + svc + "-1", Service: svc, Project: project,
			Image: image, ImageID: demoImageID(image), State: Running, Status: "Up", Created: now.Add(-ago),
			IPs: ips, Mounts: mounts, Ports: ports, Exposed: exposed,
			Dir: "/home/you/" + project, Files: []string{"/home/you/" + project + "/compose.yaml"},
		}
		for n := range ips {
			c.Networks = append(c.Networks, n)
		}
		sort.Strings(c.Networks)
		for _, m := range mounts {
			if m.Type == "volume" {
				c.Volumes = append(c.Volumes, m.Name)
			}
		}
		return c
	}
	d.ctrs = []Container{
		mk("shopfront", "db", "postgres:17", map[string]string{"shopfront_back": "172.21.0.2"},
			[]Mount{vol("shopfront_pgdata", "/var/lib/postgresql/data")}, nil, []string{"5432/tcp"}, 2*time.Hour+15*time.Minute),
		mk("shopfront", "cache", "redis:7.4", map[string]string{"shopfront_back": "172.21.0.3"},
			[]Mount{vol("shopfront_redisdata", "/data")}, nil, []string{"6379/tcp"}, 2*time.Hour+14*time.Minute),
		mk("shopfront", "api", "shopfront-api:dev", map[string]string{"shopfront_front": "172.20.0.3", "shopfront_back": "172.21.0.4"},
			nil, []string{"3000→3000"}, nil, 2*time.Hour+13*time.Minute),
		mk("shopfront", "web", "nginx:1.27-alpine", map[string]string{"shopfront_front": "172.20.0.2"},
			[]Mount{{Type: "bind", Source: "/home/you/shopfront/nginx.conf", Dest: "/etc/nginx/nginx.conf"}}, []string{"8080→80"}, nil, 2*time.Hour+12*time.Minute),
		mk("blog", "mysql", "mysql:8.4", map[string]string{"blog_default": "172.22.0.2"},
			[]Mount{vol("blog_mysql", "/var/lib/mysql")}, nil, []string{"3306/tcp", "33060/tcp"}, 26*time.Hour),
		mk("blog", "ghost", "ghost:5-alpine", map[string]string{"blog_default": "172.22.0.3"},
			[]Mount{vol("blog_content", "/var/lib/ghost/content")}, []string{"2368→2368"}, nil, 26*time.Hour),
	}
	img := func(name string, size uint64, ago time.Duration) Image {
		id, tags := demoImageID(name), []string{name}
		if name == "<none>" {
			tags = []string{"<none>:<none>"}
		}
		return Image{ID: id, Tags: tags, Size: size * mb, Created: now.Add(-ago)}
	}
	day := 24 * time.Hour
	d.images = []Image{
		img("shopfront-api:dev", 212, 3*time.Hour), img("shopfront-worker:dev", 198, 3*time.Hour),
		img("<none>", 205, 2*day), img("nginx:1.27-alpine", 48, 9*day), img("postgres:17", 438, 12*day),
		img("redis:7.4", 117, 20*day), img("ghost:5-alpine", 580, 31*day), img("mysql:8.4", 590, 40*day),
	}
	d.vols = []Volume{demoVol("blog_content"), demoVol("blog_mysql"), demoVol("old_cache"), demoVol("shopfront_pgdata"), demoVol("shopfront_redisdata")}
	d.nets = []Network{
		{ID: "n1", Name: "blog_default", Driver: "bridge", Scope: "local", Subnet: "172.22.0.0/16", Gateway: "172.22.0.1"},
		{ID: "n0", Name: "bridge", Driver: "bridge", Scope: "local", Subnet: "172.17.0.0/16", Gateway: "172.17.0.1"},
		{ID: "nh", Name: "host", Driver: "host", Scope: "local"},
		{ID: "nn", Name: "none", Driver: "null", Scope: "local"},
		{ID: "n4", Name: "old_test_default", Driver: "bridge", Scope: "local", Subnet: "172.23.0.0/16", Gateway: "172.23.0.1"},
		{ID: "n3", Name: "shopfront_back", Driver: "bridge", Scope: "local", Subnet: "172.21.0.0/16", Gateway: "172.21.0.1", Internal: true},
		{ID: "n2", Name: "shopfront_front", Driver: "bridge", Scope: "local", Subnet: "172.20.0.0/16", Gateway: "172.20.0.1"},
	}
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
		Images:     append([]Image(nil), d.images...),
		Volumes:    append([]Volume(nil), d.vols...),
		Networks:   append([]Network(nil), d.nets...),
	}, nil
}

func (d *Demo) Inspect(_ context.Context, id string) (Details, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c := d.find(id)
	if c == nil {
		return Details{}, fmt.Errorf("no such container %s", id)
	}
	cmds := map[string]string{
		"db": "docker-entrypoint.sh postgres", "cache": "docker-entrypoint.sh redis-server", "api": "node dist/server.js",
		"web": "/docker-entrypoint.sh nginx -g daemon off;", "worker": "node dist/worker.js",
		"mysql": "docker-entrypoint.sh mysqld", "ghost": "docker-entrypoint.sh node current/index.js",
	}
	det := Details{Started: c.Created, Cmd: cmds[c.Service], Platform: "linux/amd64", OS: demoOS[c.Image]}
	if c.State == Running || c.State == Unhealthy {
		det.Pid = 4100 + 37*len(c.Name)*(1+int(c.Service[0])%7)
	}
	if c.Service == "db" && c.ExitCode != 0 {
		det.Restarts = 1
	}
	return det, nil
}

func (d *Demo) Remove(_ context.Context, kind, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch kind {
	case "container":
		for i, c := range d.ctrs {
			if c.ID == id {
				d.ctrs = append(d.ctrs[:i], d.ctrs[i+1:]...)
				d.emit(Event{Type: "container", Action: "destroy", ID: c.ID, Name: c.Name})
				return nil
			}
		}
	case "image":
		for i, im := range d.images {
			if im.ID == id {
				for _, c := range d.ctrs {
					if c.ImageID == id {
						return fmt.Errorf("image is being used by %s", c.Name)
					}
				}
				d.images = append(d.images[:i], d.images[i+1:]...)
				return nil
			}
		}
	case "volume":
		for i, v := range d.vols {
			if v.Name == id {
				d.vols = append(d.vols[:i], d.vols[i+1:]...)
				return nil
			}
		}
	case "network":
		for i, n := range d.nets {
			if n.ID == id || n.Name == id {
				d.nets = append(d.nets[:i], d.nets[i+1:]...)
				return nil
			}
		}
	}
	return fmt.Errorf("no such %s %s", kind, id)
}

func (d *Demo) Prune(_ context.Context, kind string) (PruneResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var r PruneResult
	used := map[string]bool{}
	for _, c := range d.ctrs {
		used[c.ImageID] = true
		for _, n := range c.Networks {
			used["net:"+n] = true
		}
		for _, v := range c.Volumes {
			used["vol:"+v] = true
		}
	}
	switch kind {
	case "container":
		keep := d.ctrs[:0]
		for _, c := range d.ctrs {
			if c.State == Stopped || c.State == Crashed || c.State == Created {
				r.Count++
				d.emit(Event{Type: "container", Action: "destroy", ID: c.ID, Name: c.Name})
				continue
			}
			keep = append(keep, c)
		}
		d.ctrs = keep
	case "image":
		keep := d.images[:0]
		for _, im := range d.images {
			if im.Dangling() && !used[im.ID] {
				r.Count++
				r.Space += im.Size
				continue
			}
			keep = append(keep, im)
		}
		d.images = keep
	case "network":
		keep := d.nets[:0]
		for _, n := range d.nets {
			if !n.BuiltIn() && !used["net:"+n.Name] {
				r.Count++
				continue
			}
			keep = append(keep, n)
		}
		d.nets = keep
	case "volume":
		keep := d.vols[:0]
		for _, v := range d.vols {
			if !used["vol:"+v.Name] {
				r.Count++
				r.Space += 64 * mb
				continue
			}
			keep = append(keep, v)
		}
		d.vols = keep
	default:
		return r, fmt.Errorf("can't prune %s", kind)
	}
	return r, nil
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
	c := d.find(id)
	if c == nil {
		return nil, fmt.Errorf("no such container %s", id)
	}
	src := demoLines[c.Service]
	every := map[string]time.Duration{"web": 3 * time.Second, "api": 4 * time.Second}[c.Service]
	if every == 0 {
		every = 15 * time.Second
	}
	var lines []stamped
	now := time.Now()
	for t, i := d.start.Add(-30*time.Minute), 0; t.Before(now) && len(src) > 0; t, i = t.Add(every), i+1 {
		lines = append(lines, stamped{t, src[i%len(src)]})
	}
	lines = append(lines, d.logs[c.ID]...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].t.Before(lines[j].t) })
	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.t.UTC().Format(time.RFC3339Nano) + " " + l.s
	}
	return out, nil
}

type stamped struct {
	t time.Time
	s string
}

func (d *Demo) DiskUsage(context.Context) (Disk, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	disk := Disk{BuildCache: 340 * mb, Volumes: map[string]int64{}, Containers: map[string]uint64{}}
	for _, im := range d.images {
		disk.Images += im.Size * 4 / 5
	}
	sizes := map[string]int64{"blog_content": 64, "blog_mysql": 212, "old_cache": 340, "shopfront_pgdata": 486, "shopfront_redisdata": 3}
	for _, v := range d.vols {
		disk.Volumes[v.Name] = sizes[v.Name] * mb
	}
	for _, c := range d.ctrs {
		disk.Containers[c.ID] = uint64(2+len(c.Name)%5) * mb
	}
	return disk, nil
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
	for _, l := range lines {
		d.logs[c.ID] = append(d.logs[c.ID], stamped{time.Now(), l})
	}
}

func (d *Demo) emit(e Event) {
	e.Time = time.Now()
	select {
	case d.events <- e:
	default:
	}
}

func (d *Demo) Events(ctx context.Context) <-chan Event {
	ago := func(h float64) time.Time { return time.Now().Add(-time.Duration(h * float64(time.Hour))) }
	for _, e := range []Event{
		{Type: "image", Action: "pull", ID: "postgres:17", Name: "postgres:17", Time: ago(20)},
		{Type: "container", Action: "oom", ID: "demo-db", Name: "shopfront-db-1", Time: ago(9.2)},
		{Type: "container", Action: "die", ID: "demo-db", Name: "shopfront-db-1", Attrs: map[string]string{"exitCode": "137"}, Time: ago(9.2)},
		{Type: "container", Action: "start", ID: "demo-db", Name: "shopfront-db-1", Time: ago(9.1)},
		{Type: "container", Action: "health_status", ID: "demo-mysql", Name: "blog-mysql-1", Attrs: map[string]string{"detail": "unhealthy"}, Time: ago(5.5)},
		{Type: "container", Action: "restart", ID: "demo-mysql", Name: "blog-mysql-1", Time: ago(5.4)},
		{Type: "container", Action: "die", ID: "demo-cache", Name: "shopfront-cache-1", Attrs: map[string]string{"exitCode": "0"}, Time: ago(3)},
		{Type: "container", Action: "start", ID: "demo-cache", Name: "shopfront-cache-1", Time: ago(2.9)},
	} {
		d.events <- e
	}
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
		Image: "shopfront-worker:dev", ImageID: demoImageID("shopfront-worker:dev"), Networks: []string{"shopfront_back"},
		IPs: map[string]string{"shopfront_back": "172.21.0.5"}, Created: time.Now(),
		Dir: "/home/you/shopfront", Files: []string{"/home/you/shopfront/compose.yaml"},
	})
	c := &d.ctrs[len(d.ctrs)-1]
	d.emit(Event{Type: "container", Action: "create", ID: c.ID, Name: c.Name})
	d.set(c, Running, 0, "start")
}

func (d *Demo) pull() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, im := range d.images {
		if im.Name() == "node:22-alpine" {
			return
		}
	}
	d.images = append([]Image{{ID: demoImageID("node:22-alpine"), Tags: []string{"node:22-alpine"}, Size: 160 * mb, Created: time.Now()}}, d.images...)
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
	had := map[string]bool{}
	for _, c := range d.ctrs {
		had[c.ID] = true
		if c.Service == "worker" {
			d.emit(Event{Type: "container", Action: "destroy", ID: c.ID, Name: c.Name})
		}
	}
	d.docked = map[string][]Container{}
	d.seed()
	for i := range d.ctrs {
		c := &d.ctrs[i]
		c.Created = time.Now().Add(-time.Duration(2+i) * time.Hour)
		if !had[c.ID] {
			d.emit(Event{Type: "container", Action: "create", ID: c.ID, Name: c.Name})
			d.emit(Event{Type: "container", Action: "start", ID: c.ID, Name: c.Name})
		}
	}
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

// CrashAny crashes one running container, for the web demo's button.
func (d *Demo) CrashAny() {
	d.mu.Lock()
	var id string
	for _, c := range d.ctrs {
		if c.State == Running && (id == "" || c.Service == "db") {
			id = c.ID
		}
	}
	d.mu.Unlock()
	if id != "" {
		d.crash(id, 137)
	}
}
