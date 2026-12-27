package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
	"github.com/Ferhatmedtahar/whaletop/internal/scene"
)

const sceneRows = scene.Height / 2

const (
	minW = 80
	minH = sceneRows + 11
)

func (m *Model) View() tea.View {
	v := tea.NewView(m.Render().String())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion
	return v
}

// Render draws the whole screen into a grid.
func (m *Model) Render() *grid.Grid {
	w, h := m.w, m.h
	if w <= 0 || h <= 0 {
		w, h = 80, 24
	}
	g := grid.New(w, h)
	m.regions = m.regions[:0]
	switch {
	case m.err != nil && !m.loaded:
		m.drawError(g)
	case w < minW || h < minH:
		m.drawSmall(g)
	default:
		m.drawHeader(g)
		switch {
		case m.logView != "":
			m.drawLogs(g)
		case m.tab == 4:
			m.drawHistory(g)
		case m.tab == 1:
			m.drawNetworks(g)
		case m.tab == 2:
			m.drawVolumes(g)
		case m.tab == 3:
			m.drawImages(g)
		default:
			m.drawShip(g)
		}
		m.drawFooter(g)
		if m.tab != 0 && m.logView == "" && m.hover != nil && m.confirm == nil {
			m.drawTip(g)
		}
	}
	return g
}

func (m *Model) counts() (up, down int) { return m.countsIn(m.cur) }

func (m *Model) countsIn(project string) (up, down int) {
	for _, c := range m.snap.Containers {
		if c.Project != project {
			continue
		}
		switch c.State {
		case docker.Running, docker.Unhealthy, docker.Restarting:
			up++
		case docker.Crashed:
			if !m.manual[c.ID] && !m.stopping[c.ID] {
				down++
			}
		}
	}
	return
}

func (m *Model) drawHeader(g *grid.Grid) {
	x := g.Text(1, 0, "whaletop", grid.Style{Fg: cCoral, Bold: true}, 0) + 1
	if m.opts.Demo {
		x = g.Text(x, 0, "demo", st(cDim), 0) + 1
	}
	for i, name := range tabNames {
		x0 := x
		if i == m.tab {
			x = g.Text(x, 0, fmt.Sprintf(" %d %s ", i+1, name), grid.Style{Fg: cBright, Bg: cSel, Bold: true}, 0)
			g.Put(x0+1, 0, rune('1'+i), grid.Style{Fg: cAmber, Bg: cSel, Bold: true})
		} else {
			hov := m.hover != nil && m.hover.kind == "view" && m.hover.id == fmt.Sprint(i)
			col := cDim
			if hov {
				col = cBright
			}
			g.Put(x+1, 0, rune('1'+i), st(cAmber))
			x = g.Text(x+3, 0, name, st(col), 0) + 1
		}
		m.regions = append(m.regions, region{"view", fmt.Sprint(i), x0, 0, x - 1, 0})
	}
	up, down := m.counts()
	if m.tab != 0 {
		up, down = m.countsAll()
	}
	var right string
	switch {
	case g.W >= 120:
		right = fmt.Sprintf("%d up  %d crashed  %d images  %d volumes  %d networks", up, down, len(m.snap.Images), len(m.snap.Volumes), len(m.snap.Networks))
	case g.W >= x+18:
		right = fmt.Sprintf("%d up  %d crashed", up, down)
	default:
		return
	}
	x = g.W - 1 - len([]rune(right))
	g.Text(x, 0, right, st(cDim), 0)
	g.Text(x, 0, fmt.Sprintf("%d up", up), st(cGreen), 0)
	if down > 0 {
		g.Text(x+len(fmt.Sprintf("%d up  ", up)), 0, fmt.Sprintf("%d crashed", down), st(cRed), 0)
	}
}

func (m *Model) countsAll() (up, down int) {
	for _, p := range m.order {
		u, d := m.countsIn(p)
		up, down = up+u, down+d
	}
	return
}

func (m *Model) drawProjects(g *grid.Grid, y int) {
	x := 1
	g.Text(x, y, "ships", st(cFaint), 0)
	x += 7
	for _, p := range m.order {
		pu, pd := m.countsIn(p)
		dot := cDim
		switch {
		case pd > 0:
			dot = cRed
		case pu > 0:
			dot = cGreen
		}
		name := projectName(p)
		if x+len(name)+4 > g.W-1 {
			g.Text(x, y, "…", st(cDim), 0)
			break
		}
		x0 := x
		if p == m.cur {
			x = g.Text(x, y, " ● "+name+" ", grid.Style{Fg: cBright, Bg: cSel, Bold: true}, 0)
			g.Put(x0+1, y, '●', grid.Style{Fg: dot, Bg: cSel})
		} else {
			g.Put(x+1, y, '●', st(dot))
			x = g.Text(x+3, y, name, st(cFg), 0) + 1
		}
		m.regions = append(m.regions, region{"tab", p, x0, y, x - 1, y})
		x++
	}
}

func (m *Model) drawShip(g *grid.Grid) {
	sw := g.W - 2
	if m.canvas == nil || m.canvas.W != sw {
		m.canvas = pixel.New(sw, scene.Height)
	}
	in := m.sceneInput()
	regs := m.scene.Draw(m.canvas, in)
	m.canvas.Draw(g, 1, 2)
	for _, r := range regs {
		m.regions = append(m.regions, region{r.Kind, r.ID, 1 + r.X0, 2 + r.Y0/2, 1 + r.X1, 2 + r.Y1/2})
	}
	m.drawProjects(g, 1)
	top := 3 + sceneRows
	rows := g.H - top - 2
	m.drawList(g, top, rows)
	if m.panel != "" {
		m.drawPanel(g)
	} else if m.hover != nil && m.confirm == nil {
		m.drawTip(g)
	}
}

func stateColor(s docker.State) grid.Color {
	switch s {
	case docker.Running:
		return cGreen
	case docker.Crashed:
		return cRed
	case docker.Restarting, docker.Unhealthy, docker.Created:
		return cAmber
	case docker.Paused:
		return cBlue
	}
	return cDim
}

func (m *Model) drawList(g *grid.Grid, top, rows int) {
	cs := m.visible()
	if !m.loaded {
		g.Text(2, top, "looking for docker…", st(cDim), 0)
		return
	}
	if len(cs) == 0 {
		msg := "no containers yet. start one and it will drop onto the ship."
		switch {
		case m.cur != "" && len(m.snap.Containers) > 0 || m.cur != "" && m.loaded && len(m.order) > 0:
			msg = m.cur + " is down. press U to bring it back up."
		case m.opts.Project != "":
			msg = "no containers in project " + m.opts.Project + " yet."
		}
		g.Text(2, top, msg, st(cDim), 0)
		return
	}
	cols := []int{3, 20, 46, 64, 72}
	head := []string{"name", "image", "status", "cpu", "memory"}
	for i, s := range head {
		if cols[i] < g.W-2 {
			g.Text(cols[i], top, s, st(cFaint), 0)
		}
	}
	if g.W > 90 {
		g.Text(82, top, "ports", st(cFaint), 0)
	}
	start := 0
	if m.sel >= rows-1 {
		start = m.sel - rows + 2
	}
	for i := start; i < len(cs) && i-start < rows-1; i++ {
		c := cs[i]
		y := top + 1 + i - start
		var bg grid.Color
		hov := m.hover != nil && (m.hover.kind == "box" || m.hover.kind == "row") && m.hover.id == c.ID
		if (m.focused || m.panel != "") && i == m.sel {
			bg = cSel
		} else if hov {
			bg = cHover
		}
		if bg.IsSet() {
			g.Fill(0, y, g.W-1, y, bg)
		}
		state := c.State
		if state == docker.Crashed && (m.manual[c.ID] || m.stopping[c.ID]) {
			state = docker.Stopped
		}
		s := grid.Style{Fg: stateColor(state), Bg: bg}
		g.Put(1, y, '●', s)
		g.Text(cols[0], y, c.Label(), grid.Style{Fg: cBright, Bg: bg, Bold: hov || i == m.sel && m.focused}, cols[1]-cols[0]-1)
		g.Text(cols[1], y, c.Image, grid.Style{Fg: cDim, Bg: bg}, cols[2]-cols[1]-1)
		status := m.shortStatus(c)
		if state == docker.Stopped {
			status = "stopped"
		}
		g.Text(cols[2], y, status, s, cols[3]-cols[2]-1)
		if u, ok := m.usage[c.ID]; ok && (state == docker.Running || state == docker.Unhealthy) {
			g.Text(cols[3], y, fmt.Sprintf("%5.1f%%", u.CPU), grid.Style{Fg: cDim, Bg: bg}, 0)
			g.Text(cols[4], y, docker.FormatBytes(u.Mem), grid.Style{Fg: cDim, Bg: bg}, 9)
		}
		if g.W > 90 {
			g.Text(82, y, strings.Join(c.Ports, " "), grid.Style{Fg: cDim, Bg: bg}, g.W-84)
		}
		m.regions = append(m.regions, region{"row", c.ID, 0, y, g.W - 1, y})
	}
	if hidden := len(cs) - scene.Capacity(g.W-2); hidden > 0 {
		g.Text(2, top+rows, fmt.Sprintf("+%d more than fit on the ship", hidden), st(cFaint), 0)
	}
}

func (m *Model) drawFooter(g *grid.Grid) {
	y := g.H - 1
	if m.confirm != nil {
		ask := m.confirm.ask
		if ask == "" {
			ask = strings.ToUpper(m.confirm.action[:1]) + m.confirm.action[1:] + " " + m.confirm.name + "?"
		}
		col := cAmber
		if m.confirm.danger {
			col = cRed
		}
		x := g.Text(1, y, ask+" ", grid.Style{Fg: col, Bold: true}, g.W-18)
		x0 := x
		x = g.Text(x, y, "[y] yes", grid.Style{Fg: cBright, Bg: cSel}, 0)
		m.regions = append(m.regions, region{"btn", "yes", x0, y, x - 1, y})
		x0 = x + 2
		x = g.Text(x0, y, "[n] no", grid.Style{Fg: cBright, Bg: cSel}, 0)
		m.regions = append(m.regions, region{"btn", "no", x0, y, x - 1, y})
		return
	}
	x := 1
	if m.typing || m.query != "" {
		x = g.Text(1, y, "/"+m.query, grid.Style{Fg: cAmber, Bold: true}, 0)
		if m.typing {
			g.Put(x, y, '▏', st(cAmber))
			g.Text(x+2, y, "type to filter · enter keep · esc clear", st(cDim), 0)
			return
		}
		x += 3
	}
	if m.note != "" && m.last.Sub(m.noteAt).Seconds() < 6 {
		col := []grid.Color{cGreen, cAmber, cRed}[m.noteCol]
		g.Text(x, y, m.note, st(col), g.W-x-1)
		return
	}
	keys := map[int][][2]string{
		0: {{"↑↓", "select"}, {"enter", "details"}, {"l", "logs"}, {"r", "restart"}, {"s", "stop/start"}, {"del", "remove"}, {"/", "search"}, {"x", "shell"}, {"tab", "next ship"}, {"P", "prune stopped"}, {"U D R", "project up/down/restart"}, {"c", "crew"}, {"q", "quit"}},
		1: {{"↑↓", "pick network"}, {"/", "search"}, {"del", "remove"}, {"P", "prune unused"}, {"1-5", "views"}, {"q", "quit"}},
		2: {{"↑↓", "select"}, {"/", "search"}, {"del", "remove volume"}, {"P", "prune unused"}, {"1-5", "views"}, {"q", "quit"}},
		3: {{"↑↓", "select"}, {"/", "search"}, {"del", "remove image"}, {"P", "prune dangling"}, {"1-5", "views"}, {"q", "quit"}},
		4: {{"↑↓", "scroll"}, {"/", "search"}, {"1-5", "views"}, {"q", "quit"}},
	}[m.tab]
	if m.logView != "" {
		keys = [][2]string{{"↑↓", "scroll"}, {"pgup pgdn", "page"}, {"f", "follow"}, {"/", "search"}, {"esc", "back"}}
	}
	for _, k := range keys {
		if x+len([]rune(k[0]))+len(k[1])+3 > g.W {
			break
		}
		x = g.Text(x, y, k[0], st(cFg), 0)
		x = g.Text(x+1, y, k[1], st(cDim), 0) + 2
	}
}

func (m *Model) drawTip(g *grid.Grid) {
	h := m.hover
	var title string
	var tcol grid.Color
	var lines [][2]string
	switch h.kind {
	case "box", "row":
		if h.kind == "row" {
			return
		}
		c, ok := m.find(h.id)
		if !ok {
			return
		}
		title, tcol = c.Name, m.colorOf(c)
		lines = [][2]string{{"image", c.Image}, {"status", m.shortStatus(c)}}
		if len(c.Ports) > 0 {
			lines = append(lines, [2]string{"ports", strings.Join(c.Ports, " ")})
		}
		if len(c.Networks) > 0 {
			lines = append(lines, [2]string{"network", strings.Join(c.Networks, ", ")})
		}
		if len(c.Volumes) > 0 {
			lines = append(lines, [2]string{"volume", strings.Join(c.Volumes, ", ")})
		}
		if u, ok := m.usage[c.ID]; ok {
			lines = append(lines, [2]string{"usage", fmt.Sprintf("%.1f%% cpu · %s", u.CPU, docker.FormatBytes(u.Mem))})
		}
		lines = append(lines, [2]string{"", "click for details and actions"})
	case "octo":
		title, tcol = "the "+m.opts.Crew, cCoral
		mood := "calm, everything is fine"
		up, down := m.counts()
		switch {
		case m.asleep():
			mood = "napping, nothing happened for a while"
		case down > 0:
			mood = "worried, a container crashed"
		case up == 0:
			mood = "waiting for a container"
		}
		lines = [][2]string{{"", mood}, {"", "click to say hi"}}
	case "ship":
		title, tcol = projectName(h.id), cBright
		up, down := m.countsIn(h.id)
		lines = [][2]string{{"running", fmt.Sprint(up)}, {"crashed", fmt.Sprint(down)}, {"", "click to sail over"}}
	case "tab", "view", "pick":
		return
	case "vol":
		title, tcol = "volume", grid.Hex("#d6a46a")
		lines = [][2]string{{"name", h.id}, {"used by", m.usersOf(h.id, true)}}
	case "net":
		title, tcol = "network", scene.ColorFor(h.id, true)
		lines = [][2]string{{"name", h.id}, {"members", m.usersOf(h.id, false)}}
	default:
		return
	}
	w := len([]rune(title)) + 6
	for _, l := range lines {
		if n := len([]rune(l[1])) + 13; n > w {
			w = n
		}
	}
	w = min(w, g.W-2)
	x := min(max(1, m.mouse[0]-w/2), g.W-w-1)
	y := m.mouse[1] - len(lines) - 3
	if y < 1 {
		y = m.mouse[1] + 2
	}
	m.box(g, x, y, w, len(lines)+2, title, tcol)
	for i, l := range lines {
		bx := x + 2
		if l[0] != "" {
			g.Text(bx, y+1+i, l[0], grid.Style{Fg: cDim, Bg: cPanel}, 0)
			bx += 10
		}
		col := cFg
		if l[0] == "" && i == len(lines)-1 {
			col = cDim
		}
		g.Text(bx, y+1+i, l[1], grid.Style{Fg: col, Bg: cPanel}, x+w-2-bx)
	}
}

func (m *Model) usersOf(name string, volume bool) string {
	var out []string
	for _, c := range m.snap.Containers {
		list := c.Networks
		if volume {
			list = c.Volumes
		}
		for _, n := range list {
			if n == name {
				out = append(out, c.Label())
			}
		}
	}
	if len(out) == 0 {
		return "nothing right now"
	}
	return strings.Join(out, ", ")
}

func (m *Model) box(g *grid.Grid, x, y, w, h int, title string, tcol grid.Color) {
	g.Box(x, y, w, h, cFaint, cPanel)
	g.Text(x+2, y, " "+title+" ", grid.Style{Fg: tcol, Bg: cPanel, Bold: true}, w-4)
}

func (m *Model) drawPanel(g *grid.Grid) {
	c, ok := m.find(m.panel)
	if !ok {
		m.panel = ""
		return
	}
	type kv struct {
		k, v string
		col  grid.Color
	}
	var info []kv
	add := func(k, v string, col grid.Color) {
		if v != "" {
			info = append(info, kv{k, v, col})
		}
	}
	d, hasD := m.details[c.ID]
	switch {
	case c.State == docker.Crashed && (m.manual[c.ID] || m.stopping[c.ID]):
		add("status", "● stopped", stateColor(docker.Stopped))
	case c.State == docker.Crashed:
		add("status", "● crashed, "+docker.ExitText(c.ExitCode, m.wasOOM(c.ID)), stateColor(c.State))
	default:
		add("status", "● "+m.shortStatus(c), stateColor(c.State))
	}
	add("image", c.Image, cFg)
	if hasD {
		sys := d.OS
		if d.Platform != "" {
			sys = strings.TrimSpace(sys + "  " + d.Platform)
		}
		add("system", sys, cFg)
		if d.Pid > 0 {
			add("pid", fmt.Sprint(d.Pid), cFg)
		}
		add("command", d.Cmd, cDim)
		if d.Restarts > 0 {
			add("restarts", fmt.Sprint(d.Restarts), cAmber)
		}
	}
	add("created", c.Created.Format("Jan 2 15:04"), cFg)
	ports := strings.Join(c.Ports, "  ")
	if len(c.Exposed) > 0 {
		ports = strings.TrimSpace(ports + "  inside only: " + strings.Join(c.Exposed, " "))
	}
	add("ports", ports, cFg)
	var nets []string
	for _, n := range c.Networks {
		if ip := c.IPs[n]; ip != "" {
			n += " " + ip
		}
		nets = append(nets, n)
	}
	add("networks", strings.Join(nets, " · "), cFg)
	var mounts []string
	for _, mt := range c.Mounts {
		src := mt.Name
		if mt.Type == "bind" {
			src = mt.Source
		}
		mounts = append(mounts, src+" → "+mt.Dest)
	}
	add("mounts", strings.Join(mounts, " · "), cFg)
	if u, ok := m.usage[c.ID]; ok {
		add("usage", fmt.Sprintf("%.1f%% cpu · %s memory", u.CPU, docker.FormatBytes(u.Mem)), cFg)
	}

	w := min(76, g.W-4)
	h := min(len(info)+6+len(m.logs), g.H-2)
	x, y := (g.W-w)/2, 1
	m.box(g, x, y, w, h, c.Name, m.colorOf(c))
	m.regions = append(m.regions, region{"panel", "", x, y, x + w - 1, y + h - 1})
	row := y + 1
	for _, l := range info {
		if row >= y+h-3 {
			break
		}
		g.Text(x+2, row, l.k, grid.Style{Fg: cDim, Bg: cPanel}, 0)
		g.Text(x+12, row, l.v, grid.Style{Fg: l.col, Bg: cPanel}, w-14)
		row++
	}
	row++
	if row < y+h-3 && len(m.logs) > 0 {
		g.Text(x+2, row, "recent logs", grid.Style{Fg: cDim, Bg: cPanel}, 0)
		row++
	}
	for _, l := range m.logs {
		if row >= y+h-2 {
			break
		}
		_, l = docker.SplitStamp(l)
		g.Text(x+2, row, l, grid.Style{Fg: logColor(l), Bg: cPanel}, w-4)
		row++
	}
	btns := [][2]string{{"r", "restart"}, {"s", "stop"}, {"del", "remove"}, {"l", "logs"}, {"x", "shell"}, {"close", "close"}}
	if !running(c) {
		btns = [][2]string{{"r", "start"}, {"del", "remove"}, {"l", "logs"}, {"close", "close"}}
	}
	bx, by := x+2, y+h-2
	for _, b := range btns {
		key, label := b[0], b[1]
		if key == "close" {
			key = "esc"
		}
		hov := m.hover != nil && m.hover.kind == "btn" && m.hover.id == b[0]
		bg := cPanel
		if hov {
			bg = cSel
		}
		x0 := bx
		bx = g.Text(bx, by, "["+key+"]", grid.Style{Fg: cAmber, Bg: bg, Bold: true}, 0)
		bx = g.Text(bx, by, " "+label, grid.Style{Fg: cFg, Bg: bg}, 0)
		m.regions = append(m.regions, region{"btn", b[0], x0, by, bx - 1, by})
		bx += 3
	}
}
func (m *Model) drawSmall(g *grid.Grid) {
	lines := 5
	pw, ph := m.scene.MiniSize()
	art := g.H >= lines+ph/2+3 && g.W >= pw+2
	top := (g.H - lines) / 2
	if art {
		top = (g.H - lines - ph/2 - 1) / 2
		c := pixel.New(pw, ph)
		m.scene.DrawMini(c, m.sceneInput())
		x := (g.W - pw) / 2
		c.Draw(g, x, top)
		m.regions = append(m.regions, region{"octo", "", x, top, x + pw - 1, top + ph/2})
		top += ph/2 + 1
	}
	center := func(y int, parts ...any) {
		n := 0
		for i := 0; i < len(parts); i += 2 {
			n += len([]rune(parts[i].(string)))
		}
		x := max(0, (g.W-n)/2)
		for i := 0; i < len(parts); i += 2 {
			x = g.Text(x, y, parts[i].(string), parts[i+1].(grid.Style), g.W-x)
		}
	}
	size := func(n, need int) grid.Style {
		if n < need {
			return grid.Style{Fg: cRed, Bold: true}
		}
		return grid.Style{Fg: cGreen, Bold: true}
	}
	b := grid.Style{Fg: cFg, Bold: true}
	center(top, "Terminal size too small:", b)
	center(top+1, "Width = ", b, fmt.Sprint(g.W), size(g.W, minW), " Height = ", b, fmt.Sprint(g.H), size(g.H, minH))
	center(top+3, "Needed for whaletop:", b)
	center(top+4, fmt.Sprintf("Width = %d Height = %d", minW, minH), b)
}

func (m *Model) drawError(g *grid.Grid) {
	pw, ph := m.scene.MiniSize()
	c := pixel.New(pw, ph)
	m.scene.DrawMini(c, scene.Input{Asleep: true})
	c.Draw(g, 2, 1)
	tx := pw + 5
	g.Text(tx, 2, "whaletop can't reach docker", grid.Style{Fg: cCoral, Bold: true}, 0)
	g.Text(tx, 3, m.err.Error(), st(cDim), g.W-tx-2)
	g.Text(tx, 5, "is docker running? try: docker ps", st(cFg), 0)
	g.Text(tx, 6, "or watch the demo: whaletop --demo", st(cFg), 0)
	g.Text(tx, 8, "q to quit", st(cFaint), 0)
}
