package app

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
)

type (
	diskMsg     docker.Disk
	logLinesMsg struct {
		id    string
		lines []string
	}
)

/* ---------- search ---------- */

func (m *Model) match(fields ...string) bool {
	if m.query == "" {
		return true
	}
	q := strings.ToLower(m.query)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func (m *Model) setQuery(q string) {
	m.query = q
	m.sel, m.netSel, m.volSel, m.imgSel, m.histOff, m.logOff = 0, 0, 0, 0, 0, 0
	if q == "" {
		m.typing = false
	}
}

func (m *Model) typeKey(k string) {
	switch k {
	case "enter":
		m.typing = false
	case "esc", "ctrl+c":
		m.setQuery("")
	case "backspace":
		if r := []rune(m.query); len(r) > 0 {
			m.setQuery(string(r[:len(r)-1]))
		}
	case "space":
		m.setQuery(m.query + " ")
	default:
		if len([]rune(k)) == 1 {
			m.setQuery(m.query + k)
		}
	}
}

/* ---------- logs ---------- */

func (m *Model) openLogs(c docker.Container) tea.Cmd {
	m.logView, m.logLines, m.logOff, m.panel = c.ID, nil, 0, ""
	m.sinceLg = 0
	return m.fetchLogLines(c.ID)
}

func (m *Model) fetchLogLines(id string) tea.Cmd {
	return func() tea.Msg {
		l, err := m.src.Logs(m.ctx, id, 1000)
		if err != nil {
			return nil
		}
		return logLinesMsg{id, l}
	}
}

func (m *Model) shownLogs() []string {
	if m.query == "" {
		return m.logLines
	}
	var out []string
	for _, l := range m.logLines {
		if _, text := docker.SplitStamp(l); m.match(text) {
			out = append(out, l)
		}
	}
	return out
}

func (m *Model) logKey(k string) {
	page := max(1, m.h-6)
	maxOff := max(0, len(m.shownLogs())-page)
	switch k {
	case "q", "ctrl+c", "esc", "l":
		m.logView, m.logLines = "", nil
	case "1", "2", "3", "4", "5":
		m.logView, m.logLines = "", nil
		m.setTab(int(k[0] - '1'))
	case "up", "k":
		m.logOff = min(maxOff, m.logOff+1)
	case "down", "j":
		m.logOff = max(0, m.logOff-1)
	case "pgup", "b":
		m.logOff = min(maxOff, m.logOff+page)
	case "pgdown", "space":
		m.logOff = max(0, m.logOff-page)
	case "home", "g":
		m.logOff = maxOff
	case "end", "G", "f":
		m.logOff = 0
	}
}

func logColor(s string) grid.Color {
	l := strings.ToLower(s)
	for _, w := range []string{"error", "fatal", "panic", "killed", "out of memory", "exception"} {
		if strings.Contains(l, w) {
			return cRed
		}
	}
	if strings.Contains(l, "warn") {
		return cAmber
	}
	return cFg
}

func (m *Model) drawLogs(g *grid.Grid) {
	c, ok := m.find(m.logView)
	name := m.logView
	if ok {
		name = c.Name
	}
	lines := m.shownLogs()
	top, bottom := 2, g.H-2
	page := bottom - top
	m.logOff = min(m.logOff, max(0, len(lines)-page))
	g.Fill(0, 1, g.W-1, 1, cPanel)
	x := g.Text(1, 1, "logs ", grid.Style{Fg: cDim, Bg: cPanel}, 0)
	x = g.Text(x, 1, name, grid.Style{Fg: cBright, Bg: cPanel, Bold: true}, 0) + 2
	state := "● following"
	scol := cGreen
	if m.logOff > 0 {
		state, scol = fmt.Sprintf("paused, %d lines up · f to follow", m.logOff), cAmber
	}
	x = g.Text(x, 1, state, grid.Style{Fg: scol, Bg: cPanel}, 0) + 2
	if m.query != "" {
		g.Text(x, 1, fmt.Sprintf("%d of %d lines match", len(lines), len(m.logLines)), grid.Style{Fg: cDim, Bg: cPanel}, 0)
	}
	if len(lines) == 0 {
		msg := "no logs yet"
		if m.query != "" {
			msg = "no line matches " + strconv.Quote(m.query)
		}
		g.Text(2, top+1, msg, st(cDim), 0)
		return
	}
	end := len(lines) - m.logOff
	start := max(0, end-page)
	for i, l := range lines[start:end] {
		y := top + i
		t, text := docker.SplitStamp(l)
		tx := 1
		if !t.IsZero() {
			g.Text(1, y, t.Local().Format("15:04:05"), st(cFaint), 0)
			tx = 10
		}
		g.Text(tx, y, text, st(logColor(text)), g.W-tx-1)
		if m.query != "" {
			low, q := []rune(strings.ToLower(text)), []rune(strings.ToLower(m.query))
			for j := 0; j+len(q) <= len(low) && tx+j < g.W-1; j++ {
				if string(low[j:j+len(q)]) == string(q) {
					for k := range q {
						if cell := g.At(tx+j+k, y); cell != nil {
							cell.Bg, cell.Fg, cell.Bold = grid.Hex("#5a4a1e"), cBright, true
						}
					}
				}
			}
		}
	}
}

/* ---------- history ---------- */

// trackStop notes stops asked for by someone. Docker sends kill before die,
// Podman sends stop or restart before die; a restart right after a start is
// Docker reporting one that already finished.
func (m *Model) trackStop(e docker.Event, t time.Time) {
	switch e.Action {
	case "kill", "stop":
		m.stopping[e.ID] = true
	case "restart":
		if t.Sub(m.lastStart[e.ID]) > time.Second/2 {
			m.stopping[e.ID] = true
		}
	case "oom":
		m.oom[e.ID] = true
	case "start":
		m.lastStart[e.ID] = t
		delete(m.stopping, e.ID)
		delete(m.oom, e.ID)
	}
}

type hist struct {
	t          time.Time
	icon       rune
	col        grid.Color
	who, text  string
	short      string
	crash, add bool
	restart    bool
	pull       bool
}

func (m *Model) record(e docker.Event) {
	h := hist{t: e.Time}
	if h.t.IsZero() {
		h.t = time.Now()
	}
	if e.Type == "container" {
		m.trackStop(e, h.t)
	}
	h.who = e.Name
	if c, ok := m.find(e.ID); ok {
		h.who = c.Label()
		if c.Project != "" {
			h.who = c.Project + "/" + h.who
		}
	} else if strings.Count(e.Name, "-") >= 2 {
		parts := strings.Split(e.Name, "-")
		h.who = strings.Join(parts[:len(parts)-2], "-") + "/" + parts[len(parts)-2]
	}
	if e.Type == "image" {
		switch e.Action {
		case "pull":
			h.icon, h.col, h.text, h.pull = '↓', cBlue, "image pulled", true
			h.who = e.ID
		case "delete":
			h.icon, h.col, h.text = '✕', cDim, "image removed"
		default:
			return
		}
	} else {
		switch e.Action {
		case "die":
			code, _ := strconv.Atoi(e.Attrs["exitCode"])
			if code != 0 && code != 143 && !m.stopping[e.ID] {
				h.icon, h.col, h.text, h.crash = '✖', cRed, "crashed ("+docker.ExitText(code, m.oom[e.ID])+")", true
				if tag := docker.ExitTag(code, m.oom[e.ID]); tag != "" {
					h.short = fmt.Sprintf("crashed (%d · %s)", code, tag)
				}
			} else {
				h.icon, h.col, h.text = '■', cDim, "stopped"
			}
		case "oom":
			h.icon, h.col, h.text = '✖', cRed, "ran out of memory"
		case "start":
			h.icon, h.col, h.text = '▲', cGreen, "started"
		case "restart":
			h.icon, h.col, h.text, h.restart = '↻', cAmber, "restarted", true
		case "health_status":
			if e.Attrs["detail"] != "unhealthy" {
				return
			}
			h.icon, h.col, h.text = '!', cAmber, "unhealthy"
		case "destroy":
			h.icon, h.col, h.text = '✕', cDim, "removed"
		case "create":
			h.icon, h.col, h.text, h.add = '+', cDim, "created", true
		default:
			return
		}
	}
	m.history = append(m.history, h)
	if len(m.history) > 500 {
		m.history = m.history[len(m.history)-500:]
	}
}

func (m *Model) shownHistory() []hist {
	var out []hist
	for i := len(m.history) - 1; i >= 0; i-- {
		if h := m.history[i]; m.match(h.who, h.text) {
			out = append(out, h)
		}
	}
	return out
}

func when(t time.Time) string {
	now := time.Now()
	t = t.Local()
	switch {
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		return t.Format("15:04")
	case now.Sub(t) < 48*time.Hour:
		return "yesterday " + t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

func (m *Model) drawHistory(g *grid.Grid) {
	var crashes, restarts, pulls int
	day := time.Now().Add(-24 * time.Hour)
	for _, h := range m.history {
		if h.t.Before(day) {
			continue
		}
		switch {
		case h.crash:
			crashes++
		case h.restart:
			restarts++
		case h.pull:
			pulls++
		}
	}
	x := g.Text(2, 2, "last 24 hours  ", st(cDim), 0)
	ccol := cDim
	if crashes > 0 {
		ccol = cRed
	}
	word := "crashes"
	if crashes == 1 {
		word = "crash"
	}
	x = g.Text(x, 2, fmt.Sprintf("%d %s", crashes, word), st(ccol), 0)
	x = g.Text(x, 2, fmt.Sprintf(" · %d %s · %d %s pulled", restarts, plural(restarts, "restart"), pulls, plural(pulls, "image")), st(cDim), 0)
	rows := m.shownHistory()
	if len(rows) == 0 {
		msg := "nothing has happened in the last 24 hours. quiet seas."
		if m.query != "" {
			msg = "nothing matches " + strconv.Quote(m.query)
		}
		g.Text(2, 4, msg, st(cDim), 0)
		return
	}
	page := g.H - 6
	m.histOff = min(m.histOff, max(0, len(rows)-page))
	for i, h := range rows[m.histOff:min(len(rows), m.histOff+page)] {
		y := 4 + i
		g.Text(2, y, when(h.t), st(cDim), 0)
		g.Put(19, y, h.icon, grid.Style{Fg: h.col, Bold: true})
		x := g.Text(21, y, h.who, st(cBright), 30)
		text := h.text
		if h.short != "" && len([]rune(text)) > g.W-46 {
			text = h.short
		}
		g.Text(max(x+2, 44), y, text, st(h.col), g.W-46)
	}
	if rest := len(rows) - m.histOff - page; rest > 0 {
		g.Text(2, g.H-2, fmt.Sprintf("+%d older below", rest), st(cFaint), 0)
	}
}

/* ---------- disk ---------- */

func (m *Model) fetchDisk() tea.Cmd {
	return func() tea.Msg {
		d, err := m.src.DiskUsage(m.ctx)
		if err != nil {
			return nil
		}
		return diskMsg(d)
	}
}

func (m *Model) volSize(name string) string {
	if s, ok := m.disk.Volumes[name]; ok && s >= 0 {
		return docker.FormatBytes(uint64(s))
	}
	return ""
}

/* ---------- notifications ---------- */

func (m *Model) alert(id, name, what string) {
	if !m.opts.Notify || m.opts.Demo {
		return
	}
	if t, ok := m.notified[id]; ok && time.Since(t) < time.Minute {
		return
	}
	m.notified[id] = time.Now()
	go notify("whaletop: "+name, name+" "+what)
}

func notify(title, body string) {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == '"' || r == '\\' || r < 32 {
				return -1
			}
			return r
		}, s)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("osascript", "-e", `display notification "`+clean(body)+`" with title "`+clean(title)+`"`)
	case "linux", "freebsd":
		cmd = exec.Command("notify-send", "--app-name=whaletop", clean(title), clean(body))
	default:
		return
	}
	_ = cmd.Run()
}

/* ---------- images list ---------- */

func (m *Model) images() []docker.Image {
	if m.query == "" {
		return m.snap.Images
	}
	var out []docker.Image
	for _, im := range m.snap.Images {
		if m.match(im.Name(), im.Short()) {
			out = append(out, im)
		}
	}
	return out
}
