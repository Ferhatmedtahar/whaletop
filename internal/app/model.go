package app

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/pip/internal/docker"
	"github.com/Ferhatmedtahar/pip/internal/grid"
	"github.com/Ferhatmedtahar/pip/internal/pixel"
	"github.com/Ferhatmedtahar/pip/internal/scene"
)

const fps = 15

type Options struct {
	Demo     bool
	Project  string
	Crew     string
	NapAfter time.Duration
}

type Model struct {
	src     Source
	opts    Options
	ctx     context.Context
	events  <-chan docker.Event
	w, h    int
	snap    docker.Snapshot
	loaded  bool
	err     error
	usage   map[string]docker.Usage
	scene   *scene.Scene
	canvas  *pixel.Canvas
	last    time.Time
	sinceSn time.Duration
	sinceSt time.Duration

	sel     int
	focused bool
	hover   *region
	mouse   [2]int
	panel   string
	logs    []string
	confirm *pending
	note    string
	noteCol uint8
	noteAt  time.Time
	active  time.Time
	manual  map[string]bool
	colors  map[string]int
	regions []region

	cur      string
	order    []string
	projects map[string]docker.Project
}

type pending struct {
	action, id, name, ask string
	project               bool
}

type region struct {
	kind, id       string
	x0, y0, x1, y1 int
}

type (
	tickMsg time.Time
	snapMsg struct {
		s   docker.Snapshot
		err error
	}
	eventMsg docker.Event
	statsMsg map[string]docker.Usage
	logsMsg  struct {
		id    string
		lines []string
	}
	doneMsg struct {
		action, name string
		err          error
	}
	execMsg struct{ err error }
)

func New(ctx context.Context, src Source, opts Options) *Model {
	if opts.NapAfter == 0 {
		opts.NapAfter = 3 * time.Minute
	}
	if opts.Crew == "" {
		opts.Crew = scene.Crew[0]
	}
	sc := scene.New()
	sc.SetCharacter(opts.Crew)
	return &Model{
		src: src, opts: opts, ctx: ctx,
		usage:  map[string]docker.Usage{},
		scene:  sc,
		active: time.Now(),
		manual: map[string]bool{},
		colors: map[string]int{},
		last:   time.Now(),
		cur:    "\x00",

		projects: map[string]docker.Project{},
	}
}

func (m *Model) Init() tea.Cmd {
	m.events = m.src.Events(m.ctx)
	return tea.Batch(m.fetchSnapshot(), m.listen(), tick())
}

func tick() tea.Cmd {
	return tea.Tick(time.Second/fps, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) fetchSnapshot() tea.Cmd {
	return func() tea.Msg {
		s, err := m.src.Snapshot(m.ctx)
		return snapMsg{s, err}
	}
}

func (m *Model) listen() tea.Cmd {
	return func() tea.Msg {
		e, ok := <-m.events
		if !ok {
			return nil
		}
		return eventMsg(e)
	}
}

func (m *Model) fetchStats() tea.Cmd {
	var ids []string
	for _, c := range m.snap.Containers {
		if c.State == docker.Running || c.State == docker.Unhealthy {
			ids = append(ids, c.ID)
		}
		if len(ids) == 12 {
			break
		}
	}
	return func() tea.Msg {
		out := map[string]docker.Usage{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if u, err := m.src.Stats(m.ctx, id); err == nil {
					mu.Lock()
					out[id] = u
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		return statsMsg(out)
	}
}

func (m *Model) fetchLogs(id string) tea.Cmd {
	return func() tea.Msg {
		l, _ := m.src.Logs(m.ctx, id, 6)
		return logsMsg{id, l}
	}
}

func (m *Model) run(action string, c docker.Container) tea.Cmd {
	if action == "stop" {
		m.manual[c.ID] = true
	}
	return func() tea.Msg {
		return doneMsg{action, c.Label(), m.src.Do(m.ctx, action, c.ID)}
	}
}

func (m *Model) colorOf(c docker.Container) grid.Color {
	i, ok := m.colors[c.Label()]
	if !ok {
		i = len(m.colors)
		m.colors[c.Label()] = i
	}
	return scene.BoxColor(i)
}

func (m *Model) say(s string, tone uint8) {
	m.note, m.noteCol, m.noteAt = s, tone, time.Now()
}

func (m *Model) find(id string) (docker.Container, bool) {
	for _, c := range m.snap.Containers {
		if c.ID == id {
			return c, true
		}
	}
	return docker.Container{}, false
}

func (m *Model) selected() (docker.Container, bool) {
	if vis := m.visible(); m.sel >= 0 && m.sel < len(vis) {
		return vis[m.sel], true
	}
	return docker.Container{}, false
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tickMsg:
		now := time.Time(msg)
		dt := now.Sub(m.last)
		m.last = now
		m.scene.Step(dt.Seconds(), m.sceneInput(), m.sceneWidth())
		m.sinceSn += dt
		m.sinceSt += dt
		var cmds []tea.Cmd
		if m.sinceSn > 5*time.Second {
			m.sinceSn = 0
			cmds = append(cmds, m.fetchSnapshot())
		}
		if m.sinceSt > 3*time.Second {
			m.sinceSt = 0
			cmds = append(cmds, m.fetchStats())
		}
		return m, tea.Batch(append(cmds, tick())...)
	case snapMsg:
		m.err = msg.err
		if msg.err == nil {
			first := !m.loaded
			m.snap, m.loaded = msg.s, true
			m.trackProjects()
			if n := len(m.visible()); m.sel >= n {
				m.sel = max(0, n-1)
			}
			if first {
				return m, m.fetchStats()
			}
		}
	case statsMsg:
		m.usage = msg
	case logsMsg:
		if msg.id == m.panel {
			m.logs = msg.lines
		}
	case doneMsg:
		if msg.err != nil {
			m.say(msg.action+" "+msg.name+" failed: "+msg.err.Error(), 2)
		}
		return m, m.fetchSnapshot()
	case execMsg:
		if msg.err != nil {
			m.say(msg.err.Error(), 2)
		}
	case eventMsg:
		m.onEvent(docker.Event(msg))
		return m, tea.Batch(m.listen(), m.fetchSnapshot())
	case tea.KeyPressMsg:
		return m.onKey(msg.String())
	case tea.MouseMotionMsg:
		mo := msg.Mouse()
		m.mouse = [2]int{mo.X, mo.Y}
		m.hover = m.hit(mo.X, mo.Y)
	case tea.MouseClickMsg:
		mo := msg.Mouse()
		if mo.Button == tea.MouseLeft {
			return m.onClick(mo.X, mo.Y)
		}
	}
	return m, nil
}

func (m *Model) onEvent(e docker.Event) {
	m.active = time.Now()
	name := e.Name
	here := true
	if c, ok := m.find(e.ID); ok {
		name = c.Label()
		if c.Project != m.cur {
			here = false
			if c.Project != "" {
				name = c.Project + "/" + name
			}
		}
	}
	if e.Type == "image" {
		switch e.Action {
		case "pull", "load", "tag":
			m.say("new image "+e.ID, 0)
			m.scene.Cheer()
		}
		return
	}
	switch e.Action {
	case "create":
		if here {
			m.scene.Arrive(e.ID)
		}
	case "start":
		delete(m.manual, e.ID)
		m.say("▲ "+name+" started", 0)
		if here {
			m.scene.Cheer()
		}
	case "kill", "stop":
		if e.Action == "kill" && !m.manual[e.ID] {
			m.manual[e.ID] = true
		}
	case "die":
		code, _ := strconv.Atoi(e.Attrs["exitCode"])
		if code == 0 || code == 143 || m.manual[e.ID] {
			m.say("■ "+name+" stopped", 1)
			return
		}
		m.say(fmt.Sprintf("✖ %s crashed (exit %d)", name, code), 2)
		if here {
			m.scene.Alarm(e.ID)
		}
	case "oom":
		m.say("✖ "+name+" ran out of memory", 2)
	case "restart":
		m.say("↻ "+name+" restarted", 0)
	case "health_status":
		if e.Attrs["detail"] == "unhealthy" {
			m.say("! "+name+" is unhealthy", 1)
		}
	}
}

func (m *Model) onKey(k string) (tea.Model, tea.Cmd) {
	m.active = time.Now()
	if m.confirm != nil {
		p := m.confirm
		m.confirm = nil
		if (k == "y" || k == "enter") && p.project {
			pr := m.projects[p.id]
			m.say(map[string]string{"up": "starting ", "down": "taking down ", "restart": "restarting "}[p.action]+pr.Name+"…", 0)
			return m, m.compose(pr, p.action)
		}
		if k == "y" || k == "enter" {
			if c, ok := m.find(p.id); ok {
				m.say(map[string]string{"start": "starting ", "stop": "stopping ", "restart": "restarting "}[p.action]+c.Label()+"…", 0)
				return m, m.run(p.action, c)
			}
		}
		return m, nil
	}
	n := len(m.visible())
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.panel = ""
	case "down", "j":
		if n > 0 {
			m.focused, m.sel = true, (m.sel+1)%n
		}
	case "up", "k":
		if n > 0 {
			m.focused, m.sel = true, (m.sel+n-1)%n
		}
	case "tab", "]", "right":
		m.switchProject(1)
	case "shift+tab", "[", "left":
		m.switchProject(-1)
	case "c":
		m.nextCrew()
	case "U", "shift+u", "D", "shift+d", "R", "shift+r":
		m.askProject(strings.ToLower(k[len(k)-1:]))
	case "enter":
		if c, ok := m.selected(); ok {
			if m.panel == c.ID {
				m.panel = ""
			} else {
				return m, m.open(c.ID)
			}
		}
	case "r", "s", "l", "x":
		if c, ok := m.target(); ok {
			return m, m.action(k, c)
		}
	}
	return m, nil
}

func (m *Model) target() (docker.Container, bool) {
	if m.panel != "" {
		return m.find(m.panel)
	}
	return m.selected()
}

func (m *Model) open(id string) tea.Cmd {
	m.panel, m.logs = id, nil
	if c, ok := m.find(id); ok && c.Project != m.cur {
		m.cur = c.Project
	}
	for i, c := range m.visible() {
		if c.ID == id {
			m.sel = i
		}
	}
	return m.fetchLogs(id)
}

func (m *Model) action(k string, c docker.Container) tea.Cmd {
	running := c.State == docker.Running || c.State == docker.Unhealthy || c.State == docker.Restarting
	switch k {
	case "r":
		a := "restart"
		if !running {
			a = "start"
		}
		m.confirm = &pending{action: a, id: c.ID, name: c.Label()}
	case "s":
		a := "stop"
		if !running {
			a = "start"
		}
		m.confirm = &pending{action: a, id: c.ID, name: c.Label()}
	case "l", "x":
		if m.opts.Demo {
			m.say("logs and shell open the real docker CLI, so they're off in the demo", 1)
			return nil
		}
		if k == "l" {
			cmd := exec.Command("sh", "-c", `docker logs --tail 300 "$1" 2>&1 | less -R +G`, "sh", c.Name)
			return tea.ExecProcess(cmd, func(err error) tea.Msg { return execMsg{err} })
		}
		if !running {
			m.say(c.Label()+" isn't running", 1)
			return nil
		}
		cmd := exec.Command("docker", "exec", "-it", c.Name, "sh")
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return execMsg{err} })
	}
	return nil
}

func (m *Model) onClick(x, y int) (tea.Model, tea.Cmd) {
	m.active = time.Now()
	r := m.hit(x, y)
	if m.confirm != nil {
		if r != nil && r.kind == "btn" && (r.id == "yes" || r.id == "no") {
			return m.onKey(map[string]string{"yes": "y", "no": "n"}[r.id])
		}
		m.confirm = nil
	}
	if r == nil {
		m.panel = ""
		return m, nil
	}
	switch r.kind {
	case "octo":
		m.scene.Wave()
	case "tab", "ship":
		m.cur, m.sel, m.panel = r.id, 0, ""
	case "box", "row":
		return m, m.open(r.id)
	case "btn":
		if r.id == "close" {
			m.panel = ""
			return m, nil
		}
		return m.onKey(r.id)
	}
	return m, nil
}

func (m *Model) hit(x, y int) *region {
	for i := len(m.regions) - 1; i >= 0; i-- {
		r := m.regions[i]
		if x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 {
			return &r
		}
	}
	return nil
}

func (m *Model) asleep() bool {
	if m.opts.Demo {
		return false
	}
	for _, c := range m.snap.Containers {
		if c.State == docker.Crashed || c.State == docker.Restarting {
			return false
		}
	}
	return time.Since(m.active) > m.opts.NapAfter
}

func (m *Model) sceneWidth() int {
	if m.w < 2 {
		return 60
	}
	return m.w - 2
}

func (m *Model) sceneInput() scene.Input {
	var in scene.Input
	nets, vols := map[string]bool{}, map[string]bool{}
	for i, c := range m.visible() {
		netColor := scene.ColorFor("bridge", true)
		if len(c.Networks) > 0 {
			netColor = scene.ColorFor(c.Networks[0], true)
		}
		state := c.State
		if state == docker.Crashed && m.manual[c.ID] {
			state = docker.Stopped
		}
		in.Boxes = append(in.Boxes, scene.Box{ID: c.ID, Color: m.colorOf(c), Net: netColor, State: state})
		if m.focused && i == m.sel {
			in.Selected = c.ID
		}
		for _, n := range c.Networks {
			if n != "host" && n != "none" && !nets[n] {
				nets[n] = true
				in.Flags = append(in.Flags, scene.Flag{Name: n, Color: scene.ColorFor(n, true)})
			}
		}
		for _, v := range c.Volumes {
			if !vols[v] {
				vols[v] = true
				in.Barrels = append(in.Barrels, v)
			}
		}
	}
	if m.hover != nil {
		in.Hover = m.hover.kind + ":" + m.hover.id
		if m.hover.kind == "row" {
			in.Hover = "box:" + m.hover.id
		}
	}
	in.Asleep = m.asleep()
	in.Ship = m.cur
	for _, p := range m.order {
		if p == m.cur {
			continue
		}
		up, down := m.countsIn(p)
		in.Others = append(in.Others, scene.Other{Name: p, Alert: down > 0, Live: up > 0})
	}
	return in
}

func (m *Model) visible() []docker.Container {
	var out []docker.Container
	for _, c := range m.snap.Containers {
		if c.Project == m.cur {
			out = append(out, c)
		}
	}
	return out
}

func (m *Model) trackProjects() {
	seen := map[string]bool{}
	for _, c := range m.snap.Containers {
		if !seen[c.Project] {
			seen[c.Project] = true
			if _, ok := m.projects[c.Project]; !ok {
				m.order = append(m.order, c.Project)
			}
			if c.Project != "" {
				m.projects[c.Project] = c.ProjectInfo()
			} else {
				m.projects[""] = docker.Project{}
			}
		}
	}
	if _, ok := m.projects[m.cur]; !ok && len(m.order) > 0 {
		m.cur = m.order[0]
	}
	if m.cur == "" && !seen[""] {
		m.order = remove(m.order, "")
		delete(m.projects, "")
		if len(m.order) > 0 {
			m.cur = m.order[0]
		}
	}
}

func remove(list []string, s string) []string {
	out := list[:0]
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

func (m *Model) switchProject(step int) {
	n := len(m.order)
	if n < 2 {
		return
	}
	i := 0
	for j, p := range m.order {
		if p == m.cur {
			i = j
		}
	}
	m.cur = m.order[(i+step+n)%n]
	m.sel, m.panel, m.hover = 0, "", nil
}

func (m *Model) askProject(action string) {
	if m.cur == "" {
		m.say("these containers aren't part of a compose project", 1)
		return
	}
	asks := map[string]string{
		"u": "Bring " + m.cur + " up with docker compose up -d?",
		"d": "Take " + m.cur + " down? Its containers and networks are removed, volumes stay.",
		"r": "Restart every container in " + m.cur + "?",
	}
	acts := map[string]string{"u": "up", "d": "down", "r": "restart"}
	m.confirm = &pending{action: acts[action], id: m.cur, name: m.cur, ask: asks[action], project: true}
}

func (m *Model) compose(p docker.Project, action string) tea.Cmd {
	if action == "down" {
		for _, c := range m.snap.Containers {
			if c.Project == p.Name {
				m.manual[c.ID] = true
			}
		}
	}
	return func() tea.Msg {
		return doneMsg{action, p.Name, m.src.Compose(m.ctx, p, action)}
	}
}

func projectName(p string) string {
	if p == "" {
		return "other"
	}
	return p
}

func shortStatus(c docker.Container) string {
	s := c.Status
	switch c.State {
	case docker.Crashed:
		return "crashed (" + strconv.Itoa(c.ExitCode) + ")"
	case docker.Stopped:
		return "stopped"
	}
	s = strings.Replace(s, "About an hour", "1 hour", 1)
	s = strings.Replace(s, "About a minute", "1 minute", 1)
	s = strings.Replace(s, " (healthy)", "", 1)
	s = strings.Replace(s, " (unhealthy)", " · sick", 1)
	for _, r := range [][2]string{{" seconds", "s"}, {" second", "s"}, {" minutes", "m"}, {" minute", "m"}, {" hours", "h"}, {" hour", "h"}, {" days", "d"}, {" day", "d"}, {" weeks", "w"}, {" week", "w"}} {
		s = strings.Replace(s, r[0], r[1], 1)
	}
	return strings.ToLower(s)
}

func (m *Model) nextCrew() {
	i := 0
	for j, c := range scene.Crew {
		if c == m.opts.Crew {
			i = j
		}
	}
	m.opts.Crew = scene.Crew[(i+1)%len(scene.Crew)]
	m.scene.SetCharacter(m.opts.Crew)
	m.say("the "+m.opts.Crew+" takes the helm", 0)
}
