package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/pip/internal/docker"
	"github.com/Ferhatmedtahar/pip/internal/grid"
	"github.com/Ferhatmedtahar/pip/internal/pixel"
	"github.com/Ferhatmedtahar/pip/internal/scene"
)

const sceneRows = scene.Height / 2

const (
	minW = 80
	minH = sceneRows + 10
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
		m.drawFull(g)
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
			if !m.manual[c.ID] {
				down++
			}
		}
	}
	return
}

func (m *Model) drawHeader(g *grid.Grid) {
	x := g.Text(1, 0, "pip", grid.Style{Fg: cCoral, Bold: true}, 0) + 2
	if m.opts.Demo {
		x = g.Text(x, 0, "demo", st(cDim), 0) + 2
	}
	up, down := m.counts()
	right := fmt.Sprintf("%d up  %d crashed  %d images  %d volumes  %d networks", up, down, m.snap.Images, len(m.snap.Volumes), len(m.snap.Networks))
	if g.W < 100 {
		right = fmt.Sprintf("%d up  %d crashed  %d img", up, down, m.snap.Images)
	}
	limit := g.W - len([]rune(right)) - 3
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
		if x+len(name)+4 > limit {
			g.Text(x, 0, "…", st(cDim), 0)
			break
		}
		x0 := x
		if p == m.cur {
			x = g.Text(x, 0, " ● "+name+" ", grid.Style{Fg: cBright, Bg: cSel, Bold: true}, 0)
			g.Put(x0+1, 0, '●', grid.Style{Fg: dot, Bg: cSel})
		} else {
			g.Put(x+1, 0, '●', st(dot))
			x = g.Text(x+3, 0, name, st(cFg), 0) + 1
		}
		m.regions = append(m.regions, region{"tab", p, x0, 0, x - 1, 0})
		x++
	}
	x = g.W - 1 - len([]rune(right))
	g.Text(x, 0, right, st(cDim), 0)
	g.Text(x, 0, fmt.Sprintf("%d up", up), st(cGreen), 0)
	if down > 0 {
		g.Text(x+len(fmt.Sprintf("%d up  ", up)), 0, fmt.Sprintf("%d crashed", down), st(cRed), 0)
	}
}

func (m *Model) drawFull(g *grid.Grid) {
	m.drawHeader(g)
	sw := g.W - 2
	if m.canvas == nil || m.canvas.W != sw {
		m.canvas = pixel.New(sw, scene.Height)
	}
	in := m.sceneInput()
	regs := m.scene.Draw(m.canvas, in)
	m.canvas.Draw(g, 1, 1)
	for _, r := range regs {
		kind := r.Kind
		m.regions = append(m.regions, region{kind, r.ID, 1 + r.X0, 1 + r.Y0/2, 1 + r.X1, 1 + r.Y1/2})
	}

	top := 2 + sceneRows
	rows := g.H - top - 2
	m.drawList(g, top, rows)
	m.drawFooter(g)
	if m.panel != "" {
		m.drawPanel(g)
	} else if m.hover != nil {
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
		if state == docker.Crashed && m.manual[c.ID] {
			state = docker.Stopped
		}
		s := grid.Style{Fg: stateColor(state), Bg: bg}
		g.Put(1, y, '●', s)
		g.Text(cols[0], y, c.Label(), grid.Style{Fg: cBright, Bg: bg, Bold: hov || i == m.sel && m.focused}, cols[1]-cols[0]-1)
		g.Text(cols[1], y, c.Image, grid.Style{Fg: cDim, Bg: bg}, cols[2]-cols[1]-1)
		status := shortStatus(c)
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
		x := g.Text(1, y, ask+" ", grid.Style{Fg: cAmber, Bold: true}, g.W-18)
		x0 := x
		x = g.Text(x, y, "[y] yes", grid.Style{Fg: cBright, Bg: cSel}, 0)
		m.regions = append(m.regions, region{"btn", "yes", x0, y, x - 1, y})
		x0 = x + 2
		x = g.Text(x0, y, "[n] no", grid.Style{Fg: cBright, Bg: cSel}, 0)
		m.regions = append(m.regions, region{"btn", "no", x0, y, x - 1, y})
		return
	}
	if m.note != "" && m.last.Sub(m.noteAt).Seconds() < 6 {
		col := []grid.Color{cGreen, cAmber, cRed}[m.noteCol]
		g.Text(1, y, m.note, st(col), g.W-2)
		return
	}
	keys := [][2]string{{"↑↓", "select"}, {"enter", "details"}, {"r", "restart"}, {"s", "stop/start"}, {"l", "logs"}, {"x", "shell"}, {"tab", "next ship"}, {"U D R", "project up/down/restart"}, {"c", "crew"}, {"q", "quit"}}
	x := 1
	for _, k := range keys {
		if x+len(k[0])+len(k[1])+3 > g.W {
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
		lines = [][2]string{{"image", c.Image}, {"status", shortStatus(c)}}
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
		title, tcol = "pip the "+m.opts.Crew, cCoral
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
	case "tab":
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
	w := min(70, g.W-4)
	h := 9 + len(m.logs)
	for _, ok := range []bool{len(c.Ports) > 0, len(c.Networks) > 0, len(c.Volumes) > 0} {
		if ok {
			h++
		}
	}
	if _, ok := m.usage[c.ID]; ok {
		h++
	}
	h = min(h, g.H-2)
	x, y := (g.W-w)/2, 1
	m.box(g, x, y, w, h, c.Name, m.colorOf(c))
	m.regions = append(m.regions, region{"panel", "", x, y, x + w - 1, y + h - 1})
	row := y + 1
	line := func(k, v string, col grid.Color) {
		if row >= y+h-3 {
			return
		}
		g.Text(x+2, row, k, grid.Style{Fg: cDim, Bg: cPanel}, 0)
		g.Text(x+12, row, v, grid.Style{Fg: col, Bg: cPanel}, w-14)
		row++
	}
	line("status", "● "+shortStatus(c), stateColor(c.State))
	line("image", c.Image, cFg)
	line("created", c.Created.Format("Jan 2 15:04"), cFg)
	if len(c.Ports) > 0 {
		line("ports", strings.Join(c.Ports, "  "), cFg)
	}
	if len(c.Networks) > 0 {
		line("networks", strings.Join(c.Networks, ", "), cFg)
	}
	if len(c.Volumes) > 0 {
		line("volumes", strings.Join(c.Volumes, ", "), cFg)
	}
	if u, ok := m.usage[c.ID]; ok {
		line("usage", fmt.Sprintf("%.1f%% cpu · %s memory", u.CPU, docker.FormatBytes(u.Mem)), cFg)
	}
	row++
	if row < y+h-3 {
		g.Text(x+2, row, "recent logs", grid.Style{Fg: cDim, Bg: cPanel}, 0)
		row++
	}
	for _, l := range m.logs {
		if row >= y+h-2 {
			break
		}
		g.Text(x+2, row, l, grid.Style{Fg: cFg, Bg: cPanel}, w-4)
		row++
	}
	running := c.State == docker.Running || c.State == docker.Unhealthy || c.State == docker.Restarting
	btns := [][2]string{{"r", "restart"}, {"s", "stop"}, {"l", "logs"}, {"x", "shell"}, {"close", "close"}}
	if !running {
		btns = [][2]string{{"r", "start"}, {"l", "logs"}, {"close", "close"}}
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
	center(top+3, "Needed for pip:", b)
	center(top+4, fmt.Sprintf("Width = %d Height = %d", minW, minH), b)
}

func (m *Model) drawError(g *grid.Grid) {
	pw, ph := m.scene.MiniSize()
	c := pixel.New(pw, ph)
	m.scene.DrawMini(c, scene.Input{Asleep: true})
	c.Draw(g, 2, 1)
	tx := pw + 5
	g.Text(tx, 2, "pip can't reach docker", grid.Style{Fg: cCoral, Bold: true}, 0)
	g.Text(tx, 3, m.err.Error(), st(cDim), g.W-tx-2)
	g.Text(tx, 5, "is docker running? try: docker ps", st(cFg), 0)
	g.Text(tx, 6, "or watch the demo: pipdock --demo", st(cFg), 0)
	g.Text(tx, 8, "q to quit", st(cFaint), 0)
}
