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

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
	"github.com/Ferhatmedtahar/whaletop/internal/scene"
)

const fps = 15

type Options struct {
	Demo     bool
	Project  string
	Crew     string
	View     int
	Notify   bool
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

	sel       int
	focused   bool
	hover     *region
	mouse     [2]int
	panel     string
	logs      []string
	confirm   *pending
	note      string
	noteCol   uint8
	noteAt    time.Time
	active    time.Time
	manual    map[string]bool
	stopping  map[string]bool
	lastStart map[string]time.Time
	oom       map[string]bool
	colors    map[string]int
	regions   []region

	cur      string
	order    []string
	projects map[string]docker.Project

	tab     int
	netSel  int
	volSel  int
	imgSel  int
	histOff int
	details map[string]docker.Details

	started  time.Time
	history  []hist
	logView  string
	logLines []string
	logOff   int
	sinceLg  time.Duration
	typing   bool
	query    string
	disk     docker.Disk
	sinceDf  time.Duration
	notified map[string]time.Time
}

var tabNames = []string{"ship", "networks", "volumes", "images", "history"}

type pending struct {
	action, id, name, ask, kind string
	project, danger             bool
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
	execMsg    struct{ err error }
	detailsMsg struct {
		id string
		d  docker.Details
	}
	pruneMsg struct {
		kind string
		r    docker.PruneResult
		err  error
	}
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
		usage:     map[string]docker.Usage{},
		scene:     sc,
		active:    time.Now(),
		manual:    map[string]bool{},
		stopping:  map[string]bool{},
		lastStart: map[string]time.Time{},
		oom:       map[string]bool{},
		colors:    map[string]int{},
		last:      time.Now(),

		details:  map[string]docker.Details{},
		started:  time.Now(),
		notified: map[string]time.Time{},
		tab:      min(max(opts.View, 0), len(tabNames)-1),
		cur:      "\x00",

		projects: map[string]docker.Project{},
	}
}

func (m *Model) Init() tea.Cmd {
	m.events = m.src.Events(m.ctx)
	return tea.Batch(m.fetchSnapshot(), m.listen(), m.fetchDisk(), tick())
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
	if action == "stop" || action == "restart" {
		m.manual[c.ID] = true
		m.stopping[c.ID] = true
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
		m.sinceDf += dt
		if m.sinceDf > time.Minute {
			m.sinceDf = 0
			cmds = append(cmds, m.fetchDisk())
		}
		m.sinceLg += dt
		if m.logView != "" && m.sinceLg > time.Second {
			m.sinceLg = 0
			cmds = append(cmds, m.fetchLogLines(m.logView))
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
		} else if msg.action == "remove" {
			m.say("removed "+msg.name, 0)
			return m, tea.Batch(m.fetchSnapshot(), m.fetchDisk())
		}
		return m, m.fetchSnapshot()
	case detailsMsg:
		m.details[msg.id] = msg.d
	case diskMsg:
		m.disk = docker.Disk(msg)
	case logLinesMsg:
		if msg.id == m.logView {
			m.logLines = msg.lines
		}
	case pruneMsg:
		if msg.err != nil {
			m.say("prune failed: "+msg.err.Error(), 2)
		} else {
			s := fmt.Sprintf("pruned %d %s", msg.r.Count, plural(msg.r.Count, msg.kind))
			if msg.r.Space > 0 {
				s += ", freed " + docker.FormatBytes(msg.r.Space)
			}
			m.say(s, 0)
		}
		return m, tea.Batch(m.fetchSnapshot(), m.fetchDisk())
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
	m.record(e)
	if !e.Time.IsZero() && e.Time.Before(m.started) {
		return
	}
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
		if code == 0 || code == 143 || m.manual[e.ID] || m.stopping[e.ID] {
			m.say("■ "+name+" stopped", 1)
			return
		}
		why := docker.ExitText(code, m.oom[e.ID])
		m.say(fmt.Sprintf("✖ %s crashed (%s)", name, why), 2)
		m.alert(e.ID, name, "crashed ("+why+")")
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
	if m.typing {
		m.typeKey(k)
		return m, nil
	}
	if m.confirm == nil && k == "/" {
		m.typing = true
		return m, nil
	}
	if m.confirm == nil && k == "esc" && m.query != "" {
		m.setQuery("")
		return m, nil
	}
	if m.confirm == nil && m.logView != "" {
		m.logKey(k)
		return m, nil
	}
	if m.confirm != nil {
		p := m.confirm
		m.confirm = nil
		if (k == "y" || k == "enter") && p.action == "remove" {
			m.say("removing "+p.name+"…", 0)
			return m, m.remove(p.kind, p.id, p.name)
		}
		if (k == "y" || k == "enter") && p.action == "prune" {
			m.say("pruning…", 0)
			return m, m.prune(p.kind)
		}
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
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "1", "2", "3", "4", "5":
		m.setTab(int(k[0] - '1'))
		return m, nil
	case "delete", "backspace":
		m.askRemove()
		return m, nil
	case "P", "shift+p":
		m.askPrune()
		return m, nil
	case "c":
		m.nextCrew()
		return m, nil
	}
	if m.tab != 0 {
		switch k {
		case "down", "j":
			m.moveSel(1)
		case "up", "k":
			m.moveSel(-1)
		case "tab", "right", "]":
			m.setTab((m.tab + 1) % len(tabNames))
		case "shift+tab", "left", "[":
			m.setTab((m.tab + len(tabNames) - 1) % len(tabNames))
		case "esc":
			m.setTab(0)
		}
		return m, nil
	}
	n := len(m.visible())
	switch k {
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
	return tea.Batch(m.fetchLogs(id), m.fetchDetails(id))
}

func (m *Model) fetchDetails(id string) tea.Cmd {
	return func() tea.Msg {
		d, err := m.src.Inspect(m.ctx, id)
		if err != nil {
			return nil
		}
		return detailsMsg{id, d}
	}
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
	case "l":
		return m.openLogs(c)
	case "x":
		if m.opts.Demo {
			m.say("the shell opens the real docker CLI, so it's off in the demo", 1)
			return nil
		}
		if !running {
			m.say(c.Label()+" isn't running", 1)
			return nil
		}
		cmd := exec.Command(docker.CLI(), "exec", "-it", c.Name, "sh")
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
	case "view":
		m.setTab(int(r.id[0] - '0'))
	case "pick":
		m.pick(r.id)
	case "tab", "ship":
		m.cur, m.sel, m.panel = r.id, 0, ""
	case "box", "row":
		m.tab = 0
		return m, m.open(r.id)
	case "btn":
		if r.id == "close" {
			m.panel = ""
			return m, nil
		}
		if r.id == "del" {
			return m.onKey("delete")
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
		if state == docker.Crashed && (m.manual[c.ID] || m.stopping[c.ID]) {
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
		if c.Project == m.cur && m.match(c.Label(), c.Name, c.Image) {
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
	if action == "down" || action == "restart" {
		for _, c := range m.snap.Containers {
			if c.Project == p.Name {
				m.manual[c.ID] = true
				m.stopping[c.ID] = true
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

func (m *Model) wasOOM(id string) bool {
	return m.oom[id] || m.details[id].OOM
}

func (m *Model) shortStatus(c docker.Container) string {
	s := c.Status
	switch c.State {
	case docker.Crashed:
		if tag := docker.ExitTag(c.ExitCode, m.wasOOM(c.ID)); tag != "" {
			return strconv.Itoa(c.ExitCode) + " · " + tag
		}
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

func plural(n int, kind string) string {
	if kind == "" {
		kind = "item"
	}
	if n == 1 {
		return kind
	}
	return kind + "s"
}

func (m *Model) setTab(t int) {
	if t < 0 || t >= len(tabNames) {
		return
	}
	m.tab, m.panel, m.hover, m.confirm = t, "", nil, nil
}

func (m *Model) moveSel(step int) {
	wrap := func(v, n int) int {
		if n == 0 {
			return 0
		}
		return (v + step + n) % n
	}
	switch m.tab {
	case 1:
		m.netSel = wrap(m.netSel, len(m.netList())+1)
	case 2:
		m.volSel = wrap(m.volSel, len(m.volRows()))
	case 3:
		m.imgSel = wrap(m.imgSel, len(m.images()))
	case 4:
		m.histOff = max(0, m.histOff+step)
	}
}

func (m *Model) pick(id string) {
	i, _ := strconv.Atoi(id)
	switch m.tab {
	case 1:
		m.netSel = i
	case 2:
		m.volSel = i
	case 3:
		m.imgSel = i
	}
}

func (m *Model) remove(kind, id, name string) tea.Cmd {
	if kind == "container" {
		m.manual[id] = true
		m.stopping[id] = true
		if m.panel == id {
			m.panel = ""
		}
	}
	return func() tea.Msg {
		return doneMsg{"remove", name, m.src.Remove(m.ctx, kind, id)}
	}
}

func (m *Model) prune(kind string) tea.Cmd {
	return func() tea.Msg {
		r, err := m.src.Prune(m.ctx, kind)
		return pruneMsg{kind, r, err}
	}
}

func running(c docker.Container) bool {
	return c.State == docker.Running || c.State == docker.Unhealthy || c.State == docker.Restarting
}

func (m *Model) askRemove() {
	ask := func(kind, id, name, q string, danger bool) {
		m.confirm = &pending{action: "remove", kind: kind, id: id, name: name, ask: q, danger: danger}
	}
	switch m.tab {
	case 0:
		c, ok := m.target()
		if !ok {
			return
		}
		q := "Remove " + c.Label() + "? Its volumes stay."
		if running(c) {
			q = "Stop and remove " + c.Label() + "? Its volumes stay."
		}
		ask("container", c.ID, c.Label(), q, false)
	case 1:
		nets := m.netList()
		if m.netSel == 0 || m.netSel > len(nets) {
			m.say("pick a network on the left first", 1)
			return
		}
		n := nets[m.netSel-1]
		if n.BuiltIn() {
			m.say(n.Name+" is built into docker and can't be removed", 1)
			return
		}
		if users := m.membersOf(n.Name); len(users) > 0 {
			m.say(n.Name+" is in use by "+labels(users)+". remove those containers first", 1)
			return
		}
		ask("network", n.ID, n.Name, "Remove network "+n.Name+"?", false)
	case 2:
		rows := m.volRows()
		if m.volSel >= len(rows) {
			return
		}
		r := rows[m.volSel]
		switch {
		case r.mount.Type == "bind":
			m.say("that's a folder on your machine. whaletop won't delete it", 1)
		case r.ctr != nil:
			m.say(r.mount.Name+" is in use by "+r.ctr.Label()+". remove that container first", 1)
		default:
			ask("volume", r.mount.Name, r.mount.Name, "Delete volume "+r.mount.Name+" and all the data in it for good?", true)
		}
	case 3:
		imgs := m.images()
		if m.imgSel >= len(imgs) {
			return
		}
		im := imgs[m.imgSel]
		if users := m.imageUsers(im); len(users) > 0 {
			m.say(im.Name()+" is used by "+labels(users)+". remove those containers first", 1)
			return
		}
		ask("image", im.ID, im.Name(), fmt.Sprintf("Remove image %s (%s)?", im.Name(), docker.FormatBytes(im.Size)), false)
	}
}

func (m *Model) askPrune() {
	var names []string
	var kind, what string
	var space uint64
	danger := false
	switch m.tab {
	case 0:
		kind, what = "container", "stopped container"
		for _, c := range m.snap.Containers {
			if c.State == docker.Stopped || c.State == docker.Crashed || c.State == docker.Created {
				names = append(names, c.Label())
				space += m.disk.Containers[c.ID]
			}
		}
	case 1:
		kind, what = "network", "unused network"
		for _, n := range m.netList() {
			if !n.BuiltIn() && len(m.membersOf(n.Name)) == 0 {
				names = append(names, n.Name)
			}
		}
	case 2:
		kind, what, danger = "volume", "unused volume", true
		for _, r := range m.volRows() {
			if r.ctr == nil && r.mount.Type == "volume" {
				names = append(names, r.mount.Name)
				if s := m.disk.Volumes[r.mount.Name]; s > 0 {
					space += uint64(s)
				}
			}
		}
	case 3:
		kind, what = "image", "dangling image"
		for _, im := range m.snap.Images {
			if im.Dangling() && len(m.imageUsers(im)) == 0 {
				names = append(names, im.Short())
				space += im.Size
			}
		}
	}
	if len(names) == 0 {
		m.say("no "+what+"s to prune", 0)
		return
	}
	q := fmt.Sprintf("Remove %d %s (%s)?", len(names), plural(len(names), what), strings.Join(names, ", "))
	if space > 0 {
		q = fmt.Sprintf("Remove %d %s to free %s?", len(names), plural(len(names), what), docker.FormatBytes(space))
	}
	if danger {
		q = fmt.Sprintf("Delete %d %s for good, data included? %s", len(names), plural(len(names), what), strings.Join(names, ", "))
		if space > 0 {
			q += ", " + docker.FormatBytes(space)
		}
	}
	m.confirm = &pending{action: "prune", kind: kind, name: what, ask: q, danger: danger}
}

func labels(cs []docker.Container) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Label())
	}
	return strings.Join(out, ", ")
}
