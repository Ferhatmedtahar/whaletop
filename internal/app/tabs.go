package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/scene"
)

var cVol = grid.Hex("#d6a46a")

// sorted returns every container, grouped by project.
func (m *Model) sorted() []docker.Container {
	cs := append([]docker.Container(nil), m.snap.Containers...)
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Project != cs[j].Project {
			return cs[i].Project < cs[j].Project
		}
		return cs[i].Label() < cs[j].Label()
	})
	return cs
}

// netList puts your own networks first and docker's built-in ones last.
func (m *Model) netList() []docker.Network {
	var own, builtIn []docker.Network
	for _, n := range m.snap.Networks {
		if m.query != "" && !m.match(n.Name) && !m.anyMatch(m.membersOf(n.Name)) {
			continue
		}
		if n.BuiltIn() {
			builtIn = append(builtIn, n)
		} else {
			own = append(own, n)
		}
	}
	return append(own, builtIn...)
}

func (m *Model) membersOf(net string) []docker.Container {
	var out []docker.Container
	for _, c := range m.sorted() {
		for _, n := range c.Networks {
			if n == net {
				out = append(out, c)
			}
		}
	}
	return out
}

func (m *Model) imageUsers(im docker.Image) []docker.Container {
	var out []docker.Container
	for _, c := range m.sorted() {
		if c.ImageID == im.ID || (c.ImageID == "" && c.Image == im.Name()) {
			out = append(out, c)
		}
	}
	return out
}

type volRow struct {
	ctr   *docker.Container
	mount docker.Mount
}

func (m *Model) volRows() []volRow {
	var rows []volRow
	used := map[string]bool{}
	for _, c := range m.sorted() {
		for _, mt := range c.Mounts {
			if mt.Type != "volume" && mt.Type != "bind" {
				continue
			}
			used[mt.Name] = true
			if !m.match(c.Label(), c.Image, mt.Name, mt.Source, mt.Dest) {
				continue
			}
			c := c
			rows = append(rows, volRow{&c, mt})
		}
	}
	for _, v := range m.snap.Volumes {
		if !used[v.Name] && m.match(v.Name, v.Mountpoint) {
			rows = append(rows, volRow{nil, docker.Mount{Type: "volume", Name: v.Name, Source: v.Mountpoint}})
		}
	}
	return rows
}

func netColor(n docker.Network) grid.Color {
	if n.BuiltIn() {
		return cDim
	}
	return scene.ColorFor(n.Name, true)
}

func (m *Model) titled(g *grid.Grid, x, y, w, h int, title string, tcol, border grid.Color) {
	g.Box(x, y, w, h, border, cPanel)
	if title != "" {
		g.Text(x+2, y, " "+title+" ", grid.Style{Fg: tcol, Bg: cPanel, Bold: true}, w-4)
	}
}

func clipLeft(s string, n int) string {
	r := []rune(s)
	if len(r) <= n || n < 2 {
		return s
	}
	return "…" + string(r[len(r)-n+1:])
}

/* ---------- networks ---------- */

func sideWidth(w int) int {
	if w < 100 {
		return 21
	}
	return 24
}

func (m *Model) drawNetworks(g *grid.Grid) {
	sideW := sideWidth(g.W)
	nets := m.netList()
	if m.netSel > len(nets) {
		m.netSel = 0
	}
	g.Text(2, 2, "networks", st(cFaint), 0)
	y := 3
	item := func(i int, dot rune, dcol grid.Color, name string, count string, dim bool) {
		if y >= g.H-2 {
			return
		}
		var bg grid.Color
		hov := m.hover != nil && m.hover.kind == "pick" && m.hover.id == fmt.Sprint(i)
		switch {
		case i == m.netSel:
			bg = cSel
		case hov:
			bg = cHover
		}
		if bg.IsSet() {
			g.Fill(1, y, sideW, y, bg)
		}
		g.Put(2, y, dot, grid.Style{Fg: dcol, Bg: bg})
		col := cFg
		if dim {
			col = cDim
		}
		g.Text(4, y, name, grid.Style{Fg: col, Bg: bg, Bold: i == m.netSel}, sideW-8)
		g.Text(sideW-len(count), y, count, grid.Style{Fg: cDim, Bg: bg}, 0)
		m.regions = append(m.regions, region{"pick", fmt.Sprint(i), 1, y, sideW, y})
		y++
	}
	item(0, '◆', cBright, "all networks", "", false)
	y++
	for i, n := range nets {
		cnt := len(m.membersOf(n.Name))
		c := fmt.Sprint(cnt)
		if cnt == 0 {
			c = "–"
		}
		item(i+1, '●', netColor(n), n.Name, c, n.BuiltIn() || cnt == 0)
	}
	for yy := 2; yy < g.H-1; yy++ {
		g.Put(sideW+2, yy, '│', st(cFaint))
	}
	x0, w := sideW+4, g.W-sideW-5
	if m.netSel == 0 {
		m.drawNetMatrix(g, x0, 2, w, g.H-4)
	} else {
		m.drawNetTree(g, nets[m.netSel-1], x0, 2, w, g.H-4)
	}
}

// drawNetMatrix shows every container as a row and every network as a line,
// with a dot where a container joins a network.
func (m *Model) drawNetMatrix(g *grid.Grid, x0, y0, w, h int) {
	var cols []docker.Network
	for _, n := range m.netList() {
		if len(m.membersOf(n.Name)) > 0 {
			cols = append(cols, n)
		}
	}
	var cs []docker.Container
	for _, c := range m.sorted() {
		if m.match(append([]string{c.Label(), c.Image, c.Name}, c.Networks...)...) {
			cs = append(cs, c)
		}
	}
	if len(cols) == 0 || len(cs) == 0 {
		g.Text(x0, y0+1, "no container is on a network right now", st(cDim), 0)
		return
	}
	nameW, cw := 14, 12
	if w < 70 {
		nameW, cw = 11, 11
	}
	maxCols := (w - nameW - 1) / cw
	hidden := 0
	if len(cols) > maxCols {
		hidden = len(cols) - maxCols
		cols = cols[:max(1, maxCols)]
	}
	colX := func(i int) int { return x0 + nameW + 1 + i*cw }
	labelY := y0
	top := labelY + 2
	bottom := min(y0+h-2, top+len(cs)*1+countProjects(cs)+1)
	for i, n := range cols {
		for yy := labelY + i%2 + 1; yy < bottom; yy++ {
			g.Put(colX(i), yy, '│', st(netColor(n).Mix(grid.Hex("#0f1419"), 0.45)))
		}
	}
	for i, n := range cols {
		ly := labelY + i%2
		lw := 2*cw - 1
		if i == len(cols)-1 {
			lw = x0 + w - colX(i)
		}
		g.Text(colX(i), ly, n.Name, grid.Style{Fg: netColor(n), Bold: true}, lw)
		m.regions = append(m.regions, region{"net", n.Name, colX(i), ly, colX(i) + min(len(n.Name), lw) - 1, ly})
	}
	y := top
	project := "\x00"
	for _, c := range cs {
		if y >= bottom {
			g.Text(x0, y, fmt.Sprintf("+%d more", len(cs)), st(cDim), 0)
			break
		}
		if c.Project != project {
			project = c.Project
			g.Text(x0, y, projectName(project), st(cFaint), nameW)
			y++
			if y >= bottom {
				break
			}
		}
		g.Put(x0+1, y, '●', st(stateColor(c.State)))
		g.Text(x0+3, y, c.Label(), st(cBright), nameW-3)
		last := -1
		joined := map[int]bool{}
		for i, n := range cols {
			for _, cn := range c.Networks {
				if cn == n.Name {
					joined[i] = true
					last = i
				}
			}
		}
		end := x0 + 3 + min(len([]rune(c.Label())), nameW-3) + 1
		if last >= 0 {
			for xx := end; xx < colX(last); xx++ {
				if cell := g.At(xx, y); cell != nil && cell.Ch == '│' {
					continue
				}
				g.Put(xx, y, '─', st(cDim))
			}
			for i := range cols {
				if joined[i] {
					g.Put(colX(i), y, '●', grid.Style{Fg: netColor(cols[i]), Bold: true})
					if ip := c.IPs[cols[i].Name]; ip != "" && cw > 6 {
						g.Text(colX(i)+2, y, "."+lastOctets(ip), st(cDim), cw-3)
					}
				}
			}
		}
		px := colX(len(cols)-1) + cw
		ports := append(append([]string{}, c.Ports...), c.Exposed...)
		pxEnd := x0 + w
		for _, p := range ports {
			col := cAmber
			if strings.Contains(p, "/") {
				col = cDim
			}
			if px+len([]rune(p)) > pxEnd {
				break
			}
			px = g.Text(px, y, p, st(col), 0) + 1
		}
		m.regions = append(m.regions, region{"box", c.ID, x0, y, x0 + nameW, y})
		y++
	}
	ny := min(y+1, y0+h-1)
	note := "● joined  .x.y its address  amber: open on your machine  grey: open inside docker only"
	if hidden > 0 {
		note = fmt.Sprintf("+%d more %s on the left. pick one to see it", hidden, plural(hidden, "network"))
	}
	g.Text(x0, ny, note, st(cFaint), w)
}

func countProjects(cs []docker.Container) int {
	seen := map[string]bool{}
	for _, c := range cs {
		seen[c.Project] = true
	}
	return len(seen)
}

func lastOctets(ip string) string {
	parts := strings.Split(ip, ".")
	if len(parts) == 4 {
		return parts[2] + "." + parts[3]
	}
	return ip
}

// drawNetTree draws one network as a box with arrows down to each container on it.
func (m *Model) drawNetTree(g *grid.Grid, n docker.Network, x0, y0, w, h int) {
	members := m.membersOf(n.Name)
	var info []string
	kind := n.Driver
	if n.Subnet != "" {
		kind += " · " + n.Subnet
	}
	info = append(info, kind)
	switch {
	case n.Driver == "host":
		info = append(info, "containers use your machine's network directly")
	case n.Driver == "null":
		info = append(info, "no networking at all")
	case n.Internal:
		info = append(info, "internal: no way out to the internet")
	case n.Gateway != "":
		info = append(info, "internet through gateway "+n.Gateway)
	}
	if !n.BuiltIn() && n.Driver == "bridge" {
		info = append(info, "dns 127.0.0.11: members find each other by name")
	} else if n.Name == "bridge" {
		info = append(info, "default bridge: no lookup by name")
	}
	bw := 6
	for _, l := range append(info, n.Name) {
		bw = max(bw, len([]rune(l))+4)
	}
	bw = min(bw, w)
	bh := len(info) + 2
	bx := x0 + (w-bw)/2
	m.titled(g, bx, y0, bw, bh, n.Name, netColor(n), netColor(n).Mix(grid.Hex("#0f1419"), 0.3))
	for i, l := range info {
		g.Text(bx+2, y0+1+i, l, grid.Style{Fg: cFg, Bg: cPanel}, bw-4)
	}
	if len(members) == 0 {
		g.Text(x0, y0+bh+1, "nothing is connected to "+n.Name+".", st(cDim), 0)
		if !n.BuiltIn() {
			g.Text(x0, y0+bh+2, "press del to remove it, or P to prune every unused network.", st(cDim), 0)
		}
		return
	}

	type card struct {
		c     docker.Container
		lines [][2]string
	}
	var cards []card
	tall := 0
	for _, c := range members {
		var ls [][2]string
		ls = append(ls, [2]string{c.Image, "dim"})
		if ip := c.IPs[n.Name]; ip != "" {
			ls = append(ls, [2]string{"ip " + ip, ""})
		}
		for _, p := range c.Ports {
			hp, cp, _ := strings.Cut(p, "→")
			ls = append(ls, [2]string{"your :" + hp + " → " + cp, "amber"})
		}
		if len(c.Exposed) > 0 {
			ls = append(ls, [2]string{"inside " + strings.Join(c.Exposed, " "), "dim"})
		}
		var others []string
		for _, o := range c.Networks {
			if o != n.Name {
				others = append(others, o)
			}
		}
		if len(others) > 0 {
			ls = append(ls, [2]string{"also on " + strings.Join(others, ", "), "dim"})
		}
		if len(ls) > 5 {
			ls = ls[:5]
		}
		tall = max(tall, len(ls))
		cards = append(cards, card{c, ls})
	}
	n0 := len(cards)
	cw := max(16, min(28, (w-2-(n0-1)*2)/n0))
	perRow := max(1, min(n0, w/(cw+2)))
	ch := tall + 2
	line := netColor(n)
	stemX := bx + bw/2
	y := y0 + bh
	rowsFit := max(1, (h-bh)/(ch+3))
	shown := min(len(cards), rowsFit*perRow)
	trunkX := x0
	for r := 0; r*perRow < shown; r++ {
		row := cards[r*perRow : min(shown, (r+1)*perRow)]
		busY := y + 1
		if r == 0 {
			g.Put(stemX, y, '│', st(line))
			g.Put(stemX, y-1, '┬', grid.Style{Fg: line, Bg: cPanel})
		}
		left := x0 + 1 + cw/2
		rowW := len(row)*(cw+2) - 2
		start := x0 + 1 + (w-2-rowW)/2
		if len(cards) > perRow {
			start = x0 + 2
			left = trunkX
		}
		centers := make([]int, len(row))
		for i := range row {
			centers[i] = start + i*(cw+2) + cw/2
		}
		lo, hi := centers[0], centers[len(centers)-1]
		if r == 0 {
			lo, hi = min(lo, stemX), max(hi, stemX)
		}
		if len(cards) > perRow {
			lo = trunkX
			for yy := y0 + bh + 1; yy < busY; yy++ {
				if r > 0 {
					g.Put(trunkX, yy, '│', st(line))
				}
			}
		}
		_ = left
		for xx := lo; xx <= hi; xx++ {
			g.Put(xx, busY, '─', st(line))
		}
		if r == 0 {
			g.Put(stemX, busY, '┴', st(line))
		}
		for i, cd := range row {
			cx := centers[i]
			j := '┬'
			switch {
			case cx == lo && cx == hi:
				j = '│'
			case cx == lo:
				j = '┌'
			case cx == hi:
				j = '┐'
			}
			if r == 0 && cx == stemX {
				j = '┼'
			}
			g.Put(cx, busY, j, st(line))
			g.Put(cx, busY+1, '▼', st(line))
			bx := start + i*(cw+2)
			by := busY + 2
			hov := m.hover != nil && m.hover.kind == "box" && m.hover.id == cd.c.ID
			border := cFaint
			if hov {
				border = cBright
			}
			m.titled(g, bx, by, cw, ch, "", cBright, border)
			g.Put(bx+2, by, '●', grid.Style{Fg: stateColor(cd.c.State), Bg: cPanel})
			g.Text(bx+4, by, cd.c.Label()+" ", grid.Style{Fg: cBright, Bg: cPanel, Bold: true}, cw-6)
			for k, l := range cd.lines {
				col := cFg
				switch l[1] {
				case "dim":
					col = cDim
				case "amber":
					col = cAmber
				}
				g.Text(bx+2, by+1+k, l[0], grid.Style{Fg: col, Bg: cPanel}, cw-4)
			}
			m.regions = append(m.regions, region{"box", cd.c.ID, bx, by, bx + cw - 1, by + ch - 1})
		}
		if len(cards) > perRow {
			g.Put(trunkX, busY, '├', st(line))
			if r == 0 {
				g.Put(trunkX, busY, '┌', st(line))
			}
		}
		y = busY + 2 + ch
	}
	if shown < len(cards) {
		g.Text(x0, min(y, y0+h), fmt.Sprintf("+%d more containers on %s", len(cards)-shown, n.Name), st(cDim), 0)
	}
}

/* ---------- volumes ---------- */

func (m *Model) drawVolumes(g *grid.Grid) {
	rows := m.volRows()
	if len(rows) == 0 {
		g.Text(2, 3, "no volumes or mounted folders yet", st(cDim), 0)
		return
	}
	if m.volSel >= len(rows) {
		m.volSel = len(rows) - 1
	}
	w1, w2, a2 := 18, 24, 5
	aw := min(28, max(12, (g.W-2-w1-w2-a2)/3))
	w3 := g.W - 2 - w1 - aw - w2 - a2
	hx := 1
	g.Text(hx+2, 2, "container", st(cFaint), 0)
	g.Text(hx+w1+2, 2, "path inside", st(cFaint), 0)
	g.Text(hx+w1+aw+2, 2, "volume", st(cFaint), 0)
	g.Text(hx+w1+aw+w2+a2+2, 2, "on your machine", st(cFaint), 0)
	per := 3
	fit := max(1, (g.H-5)/per)
	start := 0
	if m.volSel >= fit {
		start = m.volSel - fit + 1
	}
	y := 3
	for i := start; i < len(rows) && i < start+fit; i++ {
		r := rows[i]
		sel := i == m.volSel
		hov := m.hover != nil && m.hover.kind == "pick" && m.hover.id == fmt.Sprint(i)
		border := cFaint
		if sel {
			border = cAmber
		} else if hov {
			border = cDim
		}
		x := hx
		if r.ctr != nil {
			m.titled(g, x, y, w1, 3, "", cBright, border)
			g.Put(x+2, y+1, '●', grid.Style{Fg: stateColor(r.ctr.State), Bg: cPanel})
			g.Text(x+4, y+1, r.ctr.Label(), grid.Style{Fg: cBright, Bg: cPanel, Bold: true}, w1-6)
			g.Text(x+2, y+2, " "+projectName(r.ctr.Project)+" ", grid.Style{Fg: cDim, Bg: cPanel}, w1-4)
		} else {
			m.titled(g, x, y, w1, 3, "", cDim, cFaint)
			g.Text(x+2, y+1, "no container", grid.Style{Fg: cDim, Bg: cPanel}, w1-4)
		}
		x += w1
		acol := cDim
		if r.ctr == nil {
			acol = cFaint
		}
		for xx := x; xx < x+aw-1; xx++ {
			g.Put(xx, y+1, '─', st(acol))
		}
		g.Put(x+aw-1, y+1, '▶', st(acol))
		if r.ctr != nil {
			g.Put(x, y+1, '─', st(acol))
			g.Text(x+1, y, clipLeft(r.mount.Dest, aw-2), st(cFg), aw-2)
			if !r.mount.RW {
				g.Text(x+1, y+2, "read-only", st(cDim), aw-2)
			}
		} else {
			g.Text(x+1, y, "not used", st(cDim), aw-2)
		}
		x += aw
		if r.mount.Type == "bind" {
			m.titled(g, x, y, w2, 3, "", cFg, border)
			g.Text(x+2, y+1, "host folder", grid.Style{Fg: cFg, Bg: cPanel}, w2-4)
			g.Text(x+2, y+2, " bind mount ", grid.Style{Fg: cDim, Bg: cPanel}, w2-4)
		} else {
			m.titled(g, x, y, w2, 3, "", cVol, border)
			g.Text(x+2, y+1, r.mount.Name, grid.Style{Fg: cVol, Bg: cPanel, Bold: true}, w2-4)
			label := " volume "
			if s := m.volSize(r.mount.Name); s != "" {
				label = " volume · " + s + " "
			}
			g.Text(x+2, y+2, label, grid.Style{Fg: cDim, Bg: cPanel}, w2-4)
		}
		x += w2
		for xx := x; xx < x+a2-1; xx++ {
			g.Put(xx, y+1, '─', st(acol))
		}
		g.Put(x+a2-1, y+1, '▶', st(acol))
		x += a2
		if w3 > 8 {
			m.titled(g, x, y, w3, 3, "", cFg, border)
			g.Text(x+2, y+1, clipLeft(r.mount.Source, w3-4), grid.Style{Fg: cFg, Bg: cPanel}, w3-4)
		}
		m.regions = append(m.regions, region{"pick", fmt.Sprint(i), hx, y, g.W - 2, y + 2})
		y += per
	}
	if start+fit < len(rows) {
		g.Text(2, g.H-2, fmt.Sprintf("+%d more below", len(rows)-start-fit), st(cDim), 0)
	}
}

/* ---------- images ---------- */

func (m *Model) drawImages(g *grid.Grid) {
	imgs := m.images()
	if len(imgs) == 0 {
		msg := "no images yet"
		if m.query != "" {
			msg = "no image matches " + strconv.Quote(m.query)
		}
		g.Text(2, 3, msg, st(cDim), 0)
		return
	}
	if m.imgSel >= len(imgs) {
		m.imgSel = len(imgs) - 1
	}
	var total, dang uint64
	nd := 0
	for _, im := range m.snap.Images {
		total += im.Size
		if im.Dangling() {
			dang += im.Size
			nd++
		}
	}
	sum := fmt.Sprintf("%d images · %s", len(m.snap.Images), docker.FormatBytes(total))
	if nd > 0 {
		sum += fmt.Sprintf(" · %d dangling (%s), press P to prune", nd, docker.FormatBytes(dang))
	}
	g.Text(2, 2, sum, st(cDim), g.W-4)
	if m.disk.Volumes != nil {
		var vols uint64
		for _, s := range m.disk.Volumes {
			if s > 0 {
				vols += uint64(s)
			}
		}
		g.Text(2, 3, fmt.Sprintf("on disk: image layers %s · volumes %s · build cache %s", docker.FormatBytes(m.disk.Images), docker.FormatBytes(vols), docker.FormatBytes(m.disk.BuildCache)), st(cFaint), g.W-4)
	}
	nameW := min(34, max(22, g.W-56))
	cols := []int{3, 3 + nameW, 3 + nameW + 14, 3 + nameW + 24, 3 + nameW + 34}
	for i, h := range []string{"image", "id", "size", "created", "used by"} {
		g.Text(cols[i], 4, h, st(cFaint), 0)
	}
	fit := g.H - 9
	start := 0
	if m.imgSel >= fit {
		start = m.imgSel - fit + 1
	}
	for i := start; i < len(imgs) && i-start < fit; i++ {
		im := imgs[i]
		y := 5 + i - start
		var bg grid.Color
		hov := m.hover != nil && m.hover.kind == "pick" && m.hover.id == fmt.Sprint(i)
		if i == m.imgSel {
			bg = cSel
		} else if hov {
			bg = cHover
		}
		if bg.IsSet() {
			g.Fill(0, y, g.W-1, y, bg)
		}
		users := m.imageUsers(im)
		dot := cDim
		if len(users) > 0 {
			dot = cGreen
		}
		g.Put(1, y, '●', grid.Style{Fg: dot, Bg: bg})
		name, ncol := im.Name(), cBright
		if im.Dangling() {
			name, ncol = "<none> dangling", cDim
		}
		g.Text(cols[0], y, name, grid.Style{Fg: ncol, Bg: bg, Bold: i == m.imgSel}, nameW-1)
		g.Text(cols[1], y, im.Short(), grid.Style{Fg: cDim, Bg: bg}, 13)
		g.Text(cols[2], y, docker.FormatBytes(im.Size), grid.Style{Fg: cFg, Bg: bg}, 9)
		g.Text(cols[3], y, docker.Ago(im.Created), grid.Style{Fg: cDim, Bg: bg}, 9)
		used := "–"
		if len(users) > 0 {
			used = labels(users)
		}
		g.Text(cols[4], y, used, grid.Style{Fg: cFg, Bg: bg}, g.W-cols[4]-1)
		m.regions = append(m.regions, region{"pick", fmt.Sprint(i), 0, y, g.W - 1, y})
	}
	im := imgs[m.imgSel]
	y := g.H - 3
	g.Fill(0, y-1, g.W-1, y-1, 0)
	x := g.Text(2, y, im.Name(), grid.Style{Fg: cBright, Bold: true}, g.W-4) + 2
	parts := []string{docker.FormatBytes(im.Size), "built " + docker.Ago(im.Created)}
	if os := docker.GuessOS(im.Name()); os != "" {
		parts = append(parts, os+" (from the tag)")
	}
	if users := m.imageUsers(im); len(users) > 0 {
		parts = append(parts, "used by "+labels(users))
	} else {
		parts = append(parts, "not used by any container")
	}
	g.Text(x, y, strings.Join(parts, " · "), st(cDim), g.W-x-1)
}

func (m *Model) anyMatch(cs []docker.Container) bool {
	for _, c := range cs {
		if m.match(c.Label(), c.Image, c.Name) {
			return true
		}
	}
	return false
}
