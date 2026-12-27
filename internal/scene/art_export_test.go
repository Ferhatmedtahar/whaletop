package scene

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
)

// Set WHALETOP_ART to a folder to export the website's mood pictures and favicon.
func TestExportArt(t *testing.T) {
	dir := os.Getenv("WHALETOP_ART")
	if dir == "" {
		t.Skip("WHALETOP_ART not set")
	}
	save := func(name string, c *pixel.Canvas, scale int) {
		img := image.NewNRGBA(image.Rect(0, 0, c.W*scale, c.H*scale))
		for y := 0; y < c.H; y++ {
			for x := 0; x < c.W; x++ {
				p := c.Get(x, y)
				if !p.IsSet() {
					continue
				}
				r, g, b := p.RGB()
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						img.Set(x*scale+dx, y*scale+dy, color.NRGBA{r, g, b, 255})
					}
				}
			}
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []struct {
		name string
		mood mood
		face face
		legs int
	}{
		{"calm", calm, eyesOpen, 0},
		{"worried", worried, eyesWorried, 1},
		{"busy", busy, eyesOpen, 1},
		{"asleep", sleepy, eyesClosed, 2},
	} {
		c := pixel.New(17, 14)
		c.Sprite(octoSprite(m.face, m.legs, false), 1, 2, octoPalette(m.mood), false)
		switch m.mood {
		case worried:
			c.Sprite(glyphs["bang"], 14, 0, pixel.Palette{'#': hex("#ff6b6b")}, false)
		case sleepy:
			c.Sprite(glyphs["Z"], 13, 0, pixel.Palette{'#': hex("#c9b6ff")}, false)
		}
		save("mood-"+m.name+".png", c, 8)
	}
	c := pixel.New(16, 16)
	c.Sprite(octoSprite(eyesOpen, 0, false), 0, 2, octoPalette(calm), false)
	save("favicon-32.png", c, 2)
	save("favicon-64.png", c, 4)
	save("apple-touch-icon.png", c, 11)
}
