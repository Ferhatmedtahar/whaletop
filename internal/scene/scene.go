package scene

import (
	"math"
	"math/rand/v2"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
)

const (
	Height = 40
	deckY  = 27
	waterY = 33
	boxW   = 8
	pitch  = 9
)

type Box struct {
	ID    string
	Color grid.Color
	Net   grid.Color
	State docker.State
}

type Flag struct {
	Name  string
	Color grid.Color
}

// Other is another compose project, drawn as a small ship far away.
type Other struct {
	Name        string
	Alert, Live bool
}

type Input struct {
	Ship     string
	Others   []Other
	Boxes    []Box
	Barrels  []string
	Flags    []Flag
	Hover    string
	Selected string
	Asleep   bool
}

// Region is a clickable area in pixel coordinates.
type Region struct {
	Kind, ID       string
	X0, Y0, X1, Y1 int
}

type fx struct {
	kind         string
	x, y, vx, vy float64
	t, life      float64
	col          grid.Color
}

type hop struct {
	x0, y0, x1, y1, t, d float64
}

type Scene struct {
	t      float64
	ox, oy float64
	hop    *hop
	visit  float64
	stay   float64
	wave   float64
	cheer  float64
	blink  float64
	smoke  float64
	zz     float64
	fx     []fx
	drops  map[string]float64
	known  map[string]bool
	target string
	ship   string
	geo    geometry
	char   character
	facing int
}

func New() *Scene {
	return &Scene{blink: 3, visit: 6, drops: map[string]float64{}, known: map[string]bool{}, ox: -1, char: crew["octopus"], facing: -1}
}

type geometry struct {
	w, x0, length, cols, stackX, bowX, mastX int
	slots                                    [][2]int
	tops                                     []int
}

func layout(w, n int) geometry {
	g := geometry{w: w}
	maxCols := (w - 2 - 23 - 22) / pitch
	g.cols = (n + 1) / 2
	if g.cols < 3 {
		g.cols = 3
	}
	if g.cols > maxCols {
		g.cols = maxCols
	}
	if g.cols < 1 {
		g.cols = 1
	}
	g.length = 23 + g.cols*pitch + 22
	g.x0 = (w - g.length) / 2
	g.stackX = g.x0 + 23
	g.bowX = g.stackX + g.cols*pitch
	g.mastX = g.bowX + 15
	g.tops = make([]int, g.cols)
	for i := range g.tops {
		g.tops[i] = deckY
	}
	for i := 0; i < n && i < g.cols*3; i++ {
		col, level := i%g.cols, i/g.cols
		y := deckY - 5*(level+1)
		g.slots = append(g.slots, [2]int{g.stackX + col*pitch, y})
		g.tops[col] = y - 1
	}
	return g
}

// Capacity is how many containers fit on a ship this wide.
func Capacity(w int) int { return layout(w, 0).cols * 3 }

const swimY = waterY - 6

func (s *Scene) home() (float64, float64) {
	if s.char.swim {
		return math.Min(float64(s.geo.x0+s.geo.length+1), float64(s.geo.w-23)), swimY
	}
	return float64(s.geo.bowX), deckY - 12
}

func (s *Scene) spot(id string, in Input) (float64, float64, bool) {
	for i, b := range in.Boxes {
		if b.ID == id && i < len(s.geo.slots) {
			col := i % s.geo.cols
			if s.char.swim {
				return float64(s.geo.stackX + col*pitch - 3), swimY, true
			}
			return float64(s.geo.stackX + col*pitch - 3), math.Max(0, float64(s.geo.tops[col]-11)), true
		}
	}
	return 0, 0, false
}

func (s *Scene) jump(x, y float64) {
	if s.hop != nil || (math.Abs(x-s.ox) < 1 && math.Abs(y-s.oy) < 1) {
		return
	}
	if x > s.ox+0.5 {
		s.facing = 1
	} else if x < s.ox-0.5 {
		s.facing = -1
	}
	d := 0.5 + math.Abs(x-s.ox)/60
	s.hop = &hop{x0: s.ox, y0: s.oy, x1: x, y1: y, d: d}
}

func (s *Scene) Arrive(id string) {
	s.drops[id] = 0
	s.cheer = 1.6
}

func (s *Scene) Cheer() { s.cheer = 1.6 }

func (s *Scene) Alarm(id string) {
	s.target = id
	for i := 0; i < 14 && s.char.ink; i++ {
		a := rand.Float64() * math.Pi * 2
		sp := 3 + rand.Float64()*6
		s.fx = append(s.fx, fx{kind: "ink", x: s.ox + 7, y: s.oy + 9, vx: math.Cos(a) * sp, vy: math.Sin(a)*sp*0.6 - 1, life: 0.9 + rand.Float64()*0.6})
	}
}

func (s *Scene) Wave() {
	s.wave = 1.6
	s.fx = append(s.fx, fx{kind: "heart", x: s.ox + 10, y: s.oy - 5, vy: -4, life: 1.4})
}

func (s *Scene) Step(dt float64, in Input, w int) {
	s.t += dt
	s.geo = layout(w, len(in.Boxes))
	hx, hy := s.home()
	if in.Ship != s.ship {
		s.ship, s.target, s.hop = in.Ship, "", nil
		s.known, s.drops = map[string]bool{}, map[string]float64{}
		s.ox = -1
	}
	if s.ox < 0 {
		s.ox, s.oy = hx, hy
	}
	for _, b := range in.Boxes {
		if !s.known[b.ID] && len(s.known) > 0 {
			if _, ok := s.drops[b.ID]; !ok {
				s.drops[b.ID] = 0
			}
		}
	}
	s.known = map[string]bool{}
	for _, b := range in.Boxes {
		s.known[b.ID] = true
	}
	for id := range s.drops {
		s.drops[id] += dt / 1.8
		if s.drops[id] >= 1 {
			delete(s.drops, id)
		}
	}
	s.wave -= dt
	s.cheer -= dt
	s.blink -= dt
	if s.blink < -0.15 {
		s.blink = 2 + rand.Float64()*4
	}

	var trouble string
	for _, b := range in.Boxes {
		if b.State == docker.Crashed || b.State == docker.Restarting || b.State == docker.Unhealthy {
			if trouble == "" || b.ID == s.target {
				trouble = b.ID
			}
		}
	}

	if s.hop != nil {
		h := s.hop
		h.t += dt
		u := math.Min(1, h.t/h.d)
		s.ox = h.x0 + (h.x1-h.x0)*u
		arc := 6.0
		if s.char.swim {
			arc = -2
		}
		s.oy = h.y0 + (h.y1-h.y0)*u - math.Sin(math.Pi*u)*arc
		if u >= 1 {
			s.hop = nil
		}
	} else {
		switch {
		case trouble != "" && !in.Asleep:
			if x, y, ok := s.spot(trouble, in); ok {
				s.jump(x, y)
			}
		case in.Asleep:
			s.jump(hx, hy)
		default:
			s.visit -= dt
			if s.stay > 0 {
				s.stay -= dt
				if s.stay <= 0 {
					s.jump(hx, hy)
				}
			} else if s.visit <= 0 && len(in.Boxes) > 0 {
				s.visit = 8 + rand.Float64()*8
				b := in.Boxes[rand.IntN(len(in.Boxes))]
				if x, y, ok := s.spot(b.ID, in); ok {
					s.jump(x, y)
					s.stay = 3 + rand.Float64()*2
				}
			} else if s.stay <= 0 && (math.Abs(s.ox-hx) > 1 || math.Abs(s.oy-hy) > 1) {
				s.jump(hx, hy)
			}
		}
	}

	s.smoke -= dt
	if s.smoke <= 0 {
		s.smoke = 1.1
		x := float64(s.geo.x0 + 4)
		s.fx = append(s.fx, fx{kind: "smoke", x: x, y: deckY - 12, vx: -2 - rand.Float64(), vy: -1.6, life: 3.5, col: smokeColor(trouble != "")})
	}
	if in.Asleep {
		s.zz -= dt
		if s.zz <= 0 {
			s.zz = 1.8
			s.fx = append(s.fx, fx{kind: "z", x: s.ox + 12, y: s.oy - 2, vy: -2.2, life: 2.6})
		}
	}
	if s.cheer > 1.4 {
		for i := 0; i < 2; i++ {
			s.fx = append(s.fx, fx{kind: "spark", x: s.ox + 7 + (rand.Float64()-0.5)*20, y: s.oy + (rand.Float64()-0.5)*10, life: 0.6})
		}
	}

	live := s.fx[:0]
	for _, f := range s.fx {
		f.t += dt
		f.x += f.vx * dt
		f.y += f.vy * dt
		if f.kind == "ink" {
			f.vx *= 1 - dt*1.5
			f.vy = f.vy*(1-dt*1.5) - dt*0.5
		}
		if f.t < f.life {
			live = append(live, f)
		}
	}
	s.fx = live
}

func smokeColor(dark bool) grid.Color {
	if dark {
		return hex("#4a4f58")
	}
	return hex("#aab4c0")
}

func (s *Scene) moodOf(in Input) (mood, face) {
	switch {
	case in.Asleep:
		return sleepy, eyesClosed
	case s.wave > 0 || s.cheer > 0:
		return happy, eyesHappy
	}
	for _, b := range in.Boxes {
		if b.State == docker.Crashed {
			return worried, eyesWorried
		}
	}
	for _, b := range in.Boxes {
		if b.State == docker.Restarting || b.State == docker.Unhealthy {
			return busy, eyesOpen
		}
	}
	if s.blink < 0 {
		return calm, eyesClosed
	}
	return calm, eyesOpen
}

func (s *Scene) Draw(c *pixel.Canvas, in Input) []Region {
	c.Clear()
	g := s.geo
	var regs []Region
	t := s.t
	bob := 0
	if math.Sin(t*1.2) > 0.4 {
		bob = 1
	}

	// sky
	for i := 0; i < g.w/6; i++ {
		x, y := (i*37+11)%g.w, (i*13+3)%(deckY-8)
		col := hex("#263241")
		if math.Sin(t*1.1+float64(i)*2.3) > 0.9 {
			col = hex("#7d8da0")
		}
		c.Set(x, y, col)
	}
	mx := g.w - 7
	c.Sprite([]string{".mm.", "mmMm", "mMMm", ".mm."}, mx, 1, pixel.Palette{'m': hex("#e8e3c8"), 'M': hex("#c9c2a0")}, false)

	// sea
	sea := []grid.Color{hex("#1f5a80"), hex("#1a4c6d"), hex("#153e5a"), hex("#11324a"), hex("#0d273b")}
	for y := waterY; y < Height; y++ {
		for x := 0; x < g.w; x++ {
			v := float64(y-waterY) / float64(Height-waterY) * float64(len(sea)-1)
			i := int(v)
			if (v-float64(i))*16 > float64(bayer[y&3][x&3])+0.5 {
				i++
			}
			if i >= len(sea) {
				i = len(sea) - 1
			}
			c.Set(x, y, sea[i])
		}
	}

	regs = append(regs, s.drawHorizon(c, in, t)...)

	// flags line (networks) from funnel to mast
	fx0, fy0 := g.x0+4, deckY-11+bob
	mtop := deckY - 17 + bob
	c.Line(fx0, fy0, g.mastX, mtop, hex("#4b5664"))
	for i, f := range in.Flags {
		if i >= 6 {
			break
		}
		u := float64(i+1) / float64(min(len(in.Flags), 6)+1)
		px := fx0 + int(u*float64(g.mastX-fx0))
		py := fy0 + int(u*float64(mtop-fy0)) + 1
		tail := ".#."
		if int(t*3+float64(i))%2 == 0 {
			tail = "##."
		}
		c.Sprite([]string{"###", tail}, px-1, py, pixel.Palette{'#': f.Color}, false)
		regs = append(regs, Region{Kind: "net", ID: f.Name, X0: px - 1, Y0: py, X1: px + 1, Y1: py + 1})
	}

	// mast
	for y := mtop; y < deckY+bob; y++ {
		c.Set(g.mastX, y, hex("#c9d2de"))
	}
	c.Set(g.mastX-1, mtop+4, hex("#c9d2de"))
	c.Set(g.mastX+1, mtop+4, hex("#c9d2de"))
	if int(t*1.5)%3 != 0 {
		c.Set(g.mastX, mtop-1, hex("#fff6d0"))
	}

	// bridge and funnel
	bx := g.x0 + 2
	c.Rect(bx, deckY-7+bob, 12, 7, hex("#e7ebf1"))
	c.Rect(bx, deckY-7+bob, 12, 1, hex("#ffffff"))
	c.Rect(bx+11, deckY-6+bob, 1, 6, hex("#bcc5d2"))
	for i := 0; i < 5; i++ {
		col := hex("#25324a")
		if (i+int(t/7))%3 == 0 {
			col = hex("#ffd75e")
		}
		c.Rect(bx+1+i*2, deckY-5+bob, 1, 1, col)
		c.Rect(bx+1+i*2, deckY-3+bob, 1, 1, hex("#25324a"))
	}
	c.Rect(bx+1, deckY-11+bob, 4, 4, hex("#c8424a"))
	c.Rect(bx+1, deckY-11+bob, 4, 1, hex("#1b1f27"))
	c.Rect(bx+4, deckY-10+bob, 1, 3, hex("#9a2f37"))

	// hull
	right := g.x0 + g.length + 1
	for x := g.x0; x <= right; x++ {
		col := hex("#d5dce6")
		if (x-g.x0)%4 == 0 {
			col = hex("#9aa6b6")
		}
		c.Set(x, deckY+bob, col)
	}
	for r := 0; r <= waterY-deckY-1; r++ {
		y := deckY + 1 + r + bob
		if y > waterY {
			break
		}
		l := g.x0 + 1
		if r >= 4 {
			l += r - 3
		}
		rr := right - r*3/2
		for x := l; x <= rr; x++ {
			col := hex("#26406b")
			switch {
			case r == 0:
				col = hex("#34558a")
			case r == 3:
				col = hex("#1b2c4a")
			case r >= 4:
				col = hex("#b83a40")
			case r == 2 && (x-g.x0)%5 == 2 && x < rr-3:
				col = hex("#8fb4d9")
			}
			c.Set(x, y, col)
		}
	}
	c.Set(right-1, deckY+1+bob, hex("#7ee0a1"))

	// surface waves on top of the hull
	for x := 0; x < g.w; x++ {
		w := math.Sin(float64(x)*0.7-t*2.4) + 0.6*math.Sin(float64(x)*0.23+t*1.1)
		switch {
		case w > 1.1:
			c.Set(x, waterY, hex("#a9e2f5"))
		case w > 0.4:
			c.Set(x, waterY, hex("#4d9bc2"))
		default:
			if !c.Get(x, waterY).IsSet() || c.Get(x, waterY) == sea[0] {
				c.Set(x, waterY, hex("#2f78a3"))
			}
		}
	}
	for y := waterY + 1; y < Height; y++ {
		if math.Sin(t*2+float64(y)*1.7) > 0 {
			c.Set(mx+1+(y%2), y, hex("#6b8aa0"))
		}
	}

	// barrels (volumes) on the stern deck
	for i, v := range in.Barrels {
		if i >= 2 {
			break
		}
		x, y := g.x0+15+i*4, deckY-4+bob
		c.Sprite([]string{"TTT", "dbl", "rrr", "dbl"}, x, y, pixel.Palette{'T': hex("#d6a46a"), 'd': hex("#7b5130"), 'b': hex("#9c6b3c"), 'l': hex("#b98450"), 'r': hex("#4f3219")}, false)
		regs = append(regs, Region{Kind: "vol", ID: v, X0: x, Y0: y, X1: x + 2, Y1: y + 3})
	}

	// containers
	for i, b := range in.Boxes {
		if i >= len(g.slots) {
			break
		}
		x, y := g.slots[i][0], g.slots[i][1]+bob
		if p, ok := s.drops[b.ID]; ok {
			e := 1 - (1-p)*(1-p)
			y = int(float64(-8)+float64(y+8)*e) + 0
			if p < 0.85 {
				drawChute(c, x, y)
			}
		}
		if (b.State == docker.Restarting || b.State == docker.Crashed && s.t < 0) && int(t*16)%2 == 0 {
			x++
		}
		hl := ""
		if in.Hover == "box:"+b.ID {
			hl = "hover"
		} else if in.Selected == b.ID {
			hl = "sel"
		}
		drawBox(c, x, y, b, t, hl)
		if b.State == docker.Crashed && int(t*10)%5 == 0 {
			s.fx = append(s.fx, fx{kind: "smoke", x: float64(x + 2 + rand.IntN(4)), y: float64(y - 1), vx: rand.Float64() - 0.5, vy: -2.6, life: 2, col: hex("#6b7480")})
		}
		regs = append(regs, Region{Kind: "box", ID: b.ID, X0: x - 1, Y0: y - 1, X1: x + boxW, Y1: y + 4})
	}

	// effects behind the octopus
	for _, f := range s.fx {
		a := f.t / f.life
		switch f.kind {
		case "smoke":
			col := f.col
			if a > 0.5 {
				col = col.Darken(0.45)
			}
			c.Set(int(f.x), int(f.y), col)
			if a < 0.6 {
				c.Set(int(f.x)+1, int(f.y), col)
				c.Set(int(f.x), int(f.y)-1, col)
			}
		case "ink":
			col := hex("#3b2a52")
			if a > 0.6 {
				col = hex("#251a35")
			}
			if a < 0.5 {
				c.Rect(int(f.x), int(f.y), 2, 2, col)
			} else {
				c.Set(int(f.x), int(f.y), col)
			}
		}
	}

	// octopus
	m, fc := s.moodOf(in)
	legs := int(t*2.5) % 2
	if m == busy {
		legs = int(t*8) % 2
	}
	if m == sleepy {
		legs = 2
	}
	if s.hop != nil {
		legs = 2
	}
	arm := s.wave > 0 && int(t*6)%2 == 0
	ox, oy := int(math.Round(s.ox)), int(math.Round(s.oy))
	if s.hop == nil && m != sleepy {
		oy += bob
	}
	if s.cheer > 0 && s.hop == nil {
		oy -= int(math.Abs(math.Sin(s.cheer*9)) * 2)
	}
	flip := s.char.side && s.facing < 0
	rows := s.char.sprite(fc, legs, arm)
	c.Sprite(rows, ox, oy, s.char.palette(m), flip)
	if s.char.swim {
		s.drawSwim(c, ox, oy, len(rows[0]), len(rows), flip, m, t)
	}
	regs = append(regs, Region{Kind: "octo", X0: ox, Y0: oy, X1: ox + len(rows[0]) - 1, Y1: oy + len(rows)})
	if m == worried {
		if int(t*3)%2 == 0 {
			c.Sprite(glyphs["bang"], ox+12, oy-5, pixel.Palette{'#': hex("#ff6b6b")}, false)
		}
		c.Set(ox+1, oy+4+int(t*2)%3, hex("#8fd3ff"))
	}

	// effects in front
	for _, f := range s.fx {
		a := f.t / f.life
		x, y := int(f.x), int(f.y)
		switch f.kind {
		case "z":
			col := hex("#8fd3ff")
			if a > 0.6 {
				col = hex("#3f6f8f")
			}
			c.Sprite(glyphs["Z"], x+int(math.Sin(f.t*2)*1.2), y, pixel.Palette{'#': col}, false)
		case "heart":
			col := hex("#ff6f91")
			if a > 0.6 {
				col = hex("#a3455e")
			}
			c.Sprite(glyphs["heart"], x, y, pixel.Palette{'#': col}, false)
		case "spark":
			k := hex("#ffd75e")
			if int(f.t*10)%2 == 0 {
				k = hex("#fff6c2")
			}
			c.Set(x, y, hex("#ffffff"))
			c.Set(x-1, y, k)
			c.Set(x+1, y, k)
			c.Set(x, y-1, k)
			c.Set(x, y+1, k)
		}
	}
	return regs
}

func drawChute(c *pixel.Canvas, x, y int) {
	top := y - 7
	c.Sprite([]string{
		"..wrwrw..",
		".wrwrwrw.",
		"wrwrwrwrw",
		"s.......s",
		".s.....s.",
		"..s...s..",
	}, x-1, top, pixel.Palette{'w': hex("#f4f6fb"), 'r': hex("#e2584f"), 's': hex("#8a94a3")}, false)
}

func beacon(st docker.State, t float64, phase float64) grid.Color {
	switch st {
	case docker.Running:
		if math.Mod(t*0.7+phase, 2) > 0.15 {
			return hex("#7ee0a1")
		}
		return hex("#d7ffe6")
	case docker.Crashed:
		if int(t*4)%2 == 0 {
			return hex("#ff5252")
		}
		return hex("#5a1f24")
	case docker.Restarting, docker.Created:
		if int(t*6)%2 == 0 {
			return hex("#ffc861")
		}
		return hex("#6b4f1a")
	case docker.Unhealthy:
		return hex("#ffc861")
	case docker.Paused:
		return hex("#6cb6ff")
	}
	return hex("#3a434d")
}

func drawBox(c *pixel.Canvas, x, y int, b Box, t float64, hl string) {
	col := b.Color
	net := b.Net.Darken(0.1)
	switch b.State {
	case docker.Stopped, docker.Created:
		col, net = hex("#6b737d"), hex("#454d57")
	case docker.Crashed:
		col = col.Darken(0.3)
	case docker.Paused:
		col = col.Mix(hex("#6b737d"), 0.5)
	}
	light, dark, door := col.Lighten(0.4), col.Darken(0.3), col.Darken(0.48)
	for i := 0; i < boxW; i++ {
		c.Set(x+i, y, light)
		for r := 1; r < 4; r++ {
			k := col
			switch {
			case i == boxW-1:
				k = door
			case i%2 == 1:
				k = dark
			}
			c.Set(x+i, y+r, k)
		}
		c.Set(x+i, y+4, net)
	}
	if b.State == docker.Crashed {
		crack := hex("#2a1012")
		c.Set(x+3, y+2, crack)
		c.Set(x+4, y+1, crack)
		c.Set(x+4, y+3, crack)
	}
	c.Set(x+6, y-1, beacon(b.State, t, float64(x)*0.13))
	if hl != "" {
		k := hex("#9fb3c8")
		if hl == "sel" {
			k = hex("#ffffff")
		}
		for _, p := range [][2]int{{-1, -1}, {0, -1}, {-1, 0}, {boxW, -1}, {boxW - 1, -1}, {boxW, 0}, {-1, 5}, {-1, 4}, {0, 5}, {boxW, 5}, {boxW, 4}, {boxW - 1, 5}} {
			c.Set(x+p[0], y+p[1], k)
		}
	}
}

var bayer = [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

// MiniSize is the pixel size DrawMini needs for the current character.
func (s *Scene) MiniSize() (int, int) {
	rows := s.char.sprite(eyesOpen, 0, false)
	return len(rows[0]), len(rows)
}

// DrawMini draws only the character.
func (s *Scene) DrawMini(c *pixel.Canvas, in Input) {
	c.Clear()
	m, fc := s.moodOf(in)
	legs := int(s.t*2.5) % 2
	if m == sleepy {
		legs = 2
	}
	c.Sprite(s.char.sprite(fc, legs, s.wave > 0 && int(s.t*6)%2 == 0), 0, 0, s.char.palette(m), s.char.side && s.facing < 0)
}

var farShip = []string{
	"..w..........",
	".ww.cc.cc.c..",
	".wwccccccccc.",
	"hhhhhhhhhhhhh",
	".hhhhhhhhhhh.",
}

func (s *Scene) drawHorizon(c *pixel.Canvas, in Input, t float64) []Region {
	g := s.geo
	spots := []int{1, g.w - 22}
	for x := 16; x+13 < g.x0; x += 15 {
		spots = append(spots, x)
	}
	pal := pixel.Palette{'w': hex("#8d97a6"), 'c': hex("#55657a"), 'h': hex("#263650")}
	var regs []Region
	for i, o := range in.Others {
		if i >= len(spots) {
			break
		}
		x, y := spots[i], waterY-4
		if math.Sin(t*0.9+float64(i)*2) > 0.5 {
			y++
		}
		c.Sprite(farShip, x, y, pal, false)
		light := hex("#4b5664")
		switch {
		case o.Alert:
			if int(t*4)%2 == 0 {
				light = hex("#ff5252")
			} else {
				light = hex("#5a1f24")
			}
		case o.Live:
			light = hex("#7ee0a1")
		}
		c.Set(x+2, y-1, light)
		regs = append(regs, Region{Kind: "ship", ID: o.Name, X0: x, Y0: y - 1, X1: x + 12, Y1: y + 4})
	}
	return regs
}

func (s *Scene) drawSwim(c *pixel.Canvas, ox, oy, w, h int, flip bool, m mood, t float64) {
	deep := hex("#153e5a")
	for y := waterY + 1; y < oy+h; y++ {
		for x := ox; x < ox+w; x++ {
			if p := c.Get(x, y); p.IsSet() {
				c.Set(x, y, p.Mix(deep, 0.15+0.07*float64(y-waterY)))
			}
		}
	}
	for x := ox; x < ox+w; x++ {
		if (x+int(t*4))%3 == 0 {
			c.Set(x, waterY, hex("#a9e2f5"))
		}
	}
	if m == sleepy {
		return
	}
	spout := s.cheer > 0 || s.wave > 0 || math.Mod(t, 7) < 1.2
	if !spout {
		return
	}
	bx := ox + 16
	if flip {
		bx = ox + w - 17
	}
	h = 3 + int(t*6)%2
	spray := hex("#bfe8fb")
	for i := 1; i <= h; i++ {
		c.Set(bx, oy-i, spray)
	}
	c.Set(bx-1, oy-h-1, spray)
	c.Set(bx+1, oy-h-1, spray)
	c.Set(bx-2, oy-h, hex("#8fd3ff"))
	c.Set(bx+2, oy-h, hex("#8fd3ff"))
}
