package grid

import (
	"strconv"
	"strings"
)

// Color is a 24-bit color. The zero value means "terminal default".
type Color uint32

const set = 1 << 24

func Hex(s string) Color {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil {
		return 0
	}
	return Color(v) | set
}

func RGB(r, g, b uint8) Color { return Color(uint32(r)<<16|uint32(g)<<8|uint32(b)) | set }

func (c Color) IsSet() bool { return c&set != 0 }

func (c Color) RGB() (uint8, uint8, uint8) { return uint8(c >> 16), uint8(c >> 8), uint8(c) }

// Mix blends c toward o by t (0..1).
func (c Color) Mix(o Color, t float64) Color {
	r1, g1, b1 := c.RGB()
	r2, g2, b2 := o.RGB()
	m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return RGB(m(r1, r2), m(g1, g2), m(b1, b2))
}

func (c Color) Lighten(t float64) Color { return c.Mix(RGB(255, 255, 255), t) }
func (c Color) Darken(t float64) Color  { return c.Mix(RGB(0, 0, 0), t) }

type Style struct {
	Fg, Bg Color
	Bold   bool
}

type Cell struct {
	Ch rune
	Style
}

type Grid struct {
	W, H  int
	Cells []Cell
}

func New(w, h int) *Grid {
	g := &Grid{W: w, H: h, Cells: make([]Cell, w*h)}
	for i := range g.Cells {
		g.Cells[i].Ch = ' '
	}
	return g
}

func (g *Grid) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.W && y < g.H }

func (g *Grid) At(x, y int) *Cell {
	if !g.in(x, y) {
		return nil
	}
	return &g.Cells[y*g.W+x]
}

// Put writes a rune. A zero background keeps the one already there.
func (g *Grid) Put(x, y int, ch rune, st Style) {
	c := g.At(x, y)
	if c == nil {
		return
	}
	c.Ch = ch
	c.Fg = st.Fg
	c.Bold = st.Bold
	if st.Bg.IsSet() {
		c.Bg = st.Bg
	}
}

// Text writes s at (x, y), clipped to max cells when max > 0, and returns the next x.
func (g *Grid) Text(x, y int, s string, st Style, max int) int {
	n := 0
	for _, r := range s {
		if max > 0 && n >= max {
			break
		}
		g.Put(x+n, y, r, st)
		n++
	}
	return x + n
}

func (g *Grid) Fill(x0, y0, x1, y1 int, bg Color) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if c := g.At(x, y); c != nil {
				c.Ch, c.Fg, c.Bold, c.Bg = ' ', 0, false, bg
			}
		}
	}
}

// Box draws a rounded border with a filled inside.
func (g *Grid) Box(x, y, w, h int, border, bg Color) {
	g.Fill(x, y, x+w-1, y+h-1, bg)
	st := Style{Fg: border, Bg: bg}
	for i := 1; i < w-1; i++ {
		g.Put(x+i, y, '─', st)
		g.Put(x+i, y+h-1, '─', st)
	}
	for j := 1; j < h-1; j++ {
		g.Put(x, y+j, '│', st)
		g.Put(x+w-1, y+j, '│', st)
	}
	g.Put(x, y, '╭', st)
	g.Put(x+w-1, y, '╮', st)
	g.Put(x, y+h-1, '╰', st)
	g.Put(x+w-1, y+h-1, '╯', st)
}

// String renders the grid with 24-bit ANSI colors.
func (g *Grid) String() string {
	var b strings.Builder
	b.Grow(g.W * g.H * 4)
	for y := 0; y < g.H; y++ {
		var cur Style
		first := true
		for x := 0; x < g.W; x++ {
			c := g.Cells[y*g.W+x]
			if first || c.Style != cur {
				writeStyle(&b, c.Style, cur, first)
				cur, first = c.Style, false
			}
			b.WriteRune(c.Ch)
		}
		b.WriteString("\x1b[0m")
		if y < g.H-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func writeStyle(b *strings.Builder, s, prev Style, first bool) {
	if first || s.Bold != prev.Bold {
		if s.Bold {
			b.WriteString("\x1b[1m")
		} else if !first {
			b.WriteString("\x1b[22m")
		}
	}
	if first || s.Fg != prev.Fg {
		writeColor(b, s.Fg, 38)
	}
	if first || s.Bg != prev.Bg {
		writeColor(b, s.Bg, 48)
	}
}

func writeColor(b *strings.Builder, c Color, base int) {
	if !c.IsSet() {
		b.WriteString("\x1b[" + strconv.Itoa(base+1) + "m")
		return
	}
	r, g, bl := c.RGB()
	b.WriteString("\x1b[" + strconv.Itoa(base) + ";2;" + strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(bl)) + "m")
}
