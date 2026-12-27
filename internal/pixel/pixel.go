package pixel

import "github.com/Ferhatmedtahar/whaletop/internal/grid"

// Canvas is a small pixel buffer. Two pixels stack into one terminal cell.
type Canvas struct {
	W, H int
	Px   []grid.Color
}

type Palette map[byte]grid.Color

func New(w, h int) *Canvas { return &Canvas{W: w, H: h, Px: make([]grid.Color, w*h)} }

func (c *Canvas) Clear() {
	for i := range c.Px {
		c.Px[i] = 0
	}
}

func (c *Canvas) Set(x, y int, col grid.Color) {
	if col.IsSet() && x >= 0 && y >= 0 && x < c.W && y < c.H {
		c.Px[y*c.W+x] = col
	}
}

func (c *Canvas) Get(x, y int) grid.Color {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return 0
	}
	return c.Px[y*c.W+x]
}

func (c *Canvas) Rect(x, y, w, h int, col grid.Color) {
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			c.Set(x+i, y+j, col)
		}
	}
}

// Sprite draws rows of palette keys; '.' is transparent.
func (c *Canvas) Sprite(rows []string, x, y int, pal Palette, flip bool) {
	for j, row := range rows {
		n := len(row)
		for i := 0; i < n; i++ {
			k := row[i]
			if flip {
				k = row[n-1-i]
			}
			if k != '.' {
				c.Set(x+i, y+j, pal[k])
			}
		}
	}
}

// Line draws a straight line of pixels.
func (c *Canvas) Line(x0, y0, x1, y1 int, col grid.Color) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := sign(x1-x0), sign(y1-y0)
	e := dx + dy
	for {
		c.Set(x0, y0, col)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * e; e2 >= dy {
			e += dy
			x0 += sx
		} else {
			e += dx
			y0 += sy
		}
	}
}

// Draw copies the canvas onto the grid using half-block characters.
func (c *Canvas) Draw(g *grid.Grid, gx, gy int) {
	for r := 0; r < c.H/2; r++ {
		for x := 0; x < c.W; x++ {
			top, bot := c.Px[2*r*c.W+x], c.Px[(2*r+1)*c.W+x]
			switch {
			case !top.IsSet() && !bot.IsSet():
			case top == bot:
				g.Put(gx+x, gy+r, '█', grid.Style{Fg: top})
			case top.IsSet() && bot.IsSet():
				g.Put(gx+x, gy+r, '▀', grid.Style{Fg: top, Bg: bot})
			case top.IsSet():
				g.Put(gx+x, gy+r, '▀', grid.Style{Fg: top})
			default:
				g.Put(gx+x, gy+r, '▄', grid.Style{Fg: bot})
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
