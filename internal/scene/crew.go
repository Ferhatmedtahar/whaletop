package scene

import (
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
)

type character struct {
	sprite  func(f face, frame int, arm bool) []string
	palette func(m mood) pixel.Palette
	side    bool
	swim    bool
	ink     bool
}

// Crew lists the characters that can ride the ship.
var Crew = []string{"octopus", "seal", "whale"}

var crew = map[string]character{
	"octopus": {sprite: octoSprite, palette: octoPalette, ink: true},
	"seal":    {sprite: sealSprite, palette: sealPalette, side: true},
	"whale":   {sprite: whaleSprite, palette: whalePalette, side: true, swim: true},
}

// SetCharacter swaps who rides the ship and reports whether the name was known.
func (s *Scene) SetCharacter(name string) bool {
	c, ok := crew[name]
	if ok {
		s.char = c
		s.ox, s.hop, s.facing = -1, nil, -1
		if c.swim {
			s.facing = 1
		}
	}
	return ok
}

func tint(m mood, c grid.Color) grid.Color {
	switch m {
	case worried:
		return c.Mix(hex("#ff5a5a"), 0.3)
	case busy:
		return c.Mix(hex("#ffb066"), 0.25)
	case sleepy:
		return c.Mix(hex("#7a6ad6"), 0.4).Darken(0.1)
	case happy:
		return c.Lighten(0.08)
	}
	return c
}

func edit(rows []string) [][]byte {
	out := make([][]byte, len(rows))
	for i, r := range rows {
		out[i] = []byte(r)
	}
	return out
}

func join(rows [][]byte) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r)
	}
	return out
}

// eyes draws a two-pixel-wide eye pair at the given columns and row.
func eyes(r [][]byte, f face, xs []int, y int, skin byte) {
	for _, e := range xs {
		switch f {
		case eyesClosed:
			r[y][e], r[y][e+1] = skin, skin
			r[y+1][e], r[y+1][e+1] = 'k', 'k'
		case eyesHappy:
			r[y][e], r[y][e+1] = 'k', 'k'
			r[y+1][e], r[y+1][e+1] = skin, skin
			r[y+1][e-1], r[y+1][e+2] = 'k', 'k'
		case eyesWorried:
			r[y][e], r[y][e+1] = 'w', 'w'
			r[y+1][e], r[y+1][e+1] = 'w', 'k'
		}
	}
}

/* ---------- seal ---------- */

var sealBody = []string{
	"........oooo...",
	".......oPhhPo..",
	"......oPPPwkPo.",
	"......oPPPkkPPo",
	"......oPPcPPPko",
	".....oPPPPbbbo.",
	"....oPPPPbbbbo.",
	"..ooPPPPbbbbbo.",
}

var sealLegs = [][]string{
	{
		".oPhPPPPbbbbbo.",
		"oPPPPPPPbbbbo..",
		"osPPsPPPPosso..",
		".oo.ooooosso...",
	},
	{
		"ooPhPPPPbbbbbo.",
		"PoPPPPPPbbbbo..",
		"o.sPsPPPPosso..",
		"...oooooosso...",
	},
	{
		".oPhPPPPbbbbbo.",
		"oPPPPPPPbbbbo..",
		"osPPsPPPPPPPo..",
		".oo.ooooooooo..",
	},
}

func sealSprite(f face, frame int, arm bool) []string {
	r := edit(append(append([]string{}, sealBody...), sealLegs[frame%3]...))
	eyes(r, f, []int{10}, 2, 'P')
	if f == eyesWorried {
		r[5][12] = 'k'
	}
	if arm {
		r[8][11], r[7][12], r[6][13], r[5][14] = 's', 's', 's', 's'
		r[10][10], r[10][11], r[11][9], r[11][10] = 'P', 'o', 'o', '.'
	}
	return join(r)
}

func sealPalette(m mood) pixel.Palette {
	return pixel.Palette{
		'o': hex("#26303c"), 'P': tint(m, hex("#8fa6bd")), 'h': tint(m, hex("#c8d7e4")), 's': tint(m, hex("#6a7f95")),
		'b': hex("#e9eff5"), 'k': hex("#121821"), 'w': hex("#ffffff"), 'c': hex("#ffb7c4"),
	}
}

/* ---------- whale ---------- */

var whaleBody = []string{
	"......................",
	"..........oooooooo....",
	"....ooooooBBBBBBnBoo..",
	"....oBBBBBBBBBBBBBBBo.",
	".....oBBBBBBBBBBBBwkBo",
	"....oBBBBBBBBBBBBBkkBo",
	"....oBBBLLLLLLLLLLLLmo",
	".....oLbgbgbgbgbgbgbo.",
	"......ooFFFbgbgbgboo..",
	"........oFFFoooooo....",
	".........ooo..........",
}

var whaleTail = [][]string{
	{
		"oo...",
		"oBo..",
		".oBoo",
		"..oBB",
		".oBo.",
		"oo..o",
	},
	{
		".....",
		".....",
		"oo..o",
		"oBBBB",
		"oBo..",
		".oo.o",
	},
	{
		".....",
		"oo...",
		"oBo.o",
		".oBBB",
		"oBo..",
		"oo..o",
	},
}

func whaleSprite(f face, frame int, arm bool) []string {
	r := edit(whaleBody)
	tail := whaleTail[frame%3]
	if arm {
		tail = whaleTail[0]
		r[7][7], r[7][8], r[6][8] = 'F', 'F', 'F'
	}
	for y, row := range tail {
		copy(r[y], row)
	}
	eyes(r, f, []int{18}, 4, 'B')
	if f == eyesWorried {
		r[6][17] = 'k'
	}
	return join(r)
}

func whalePalette(m mood) pixel.Palette {
	return pixel.Palette{
		'o': hex("#1b2430"), 'B': tint(m, hex("#4f6b8a")), 'L': tint(m, hex("#7d95ae")), 'b': tint(m, hex("#dfe6ec")),
		'g': tint(m, hex("#a9b8c7")), 'F': tint(m, hex("#eef2f6")), 'n': hex("#c3ccd6"), 'm': hex("#2b3646"),
		'k': hex("#10161f"), 'w': hex("#ffffff"),
	}
}
