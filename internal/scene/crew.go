package scene

import (
	"github.com/Ferhatmedtahar/pip/internal/grid"
	"github.com/Ferhatmedtahar/pip/internal/pixel"
)

type character struct {
	sprite  func(f face, frame int, arm bool) []string
	palette func(m mood) pixel.Palette
	side    bool
}

// Crew lists the characters that can ride the ship.
var Crew = []string{"octopus", "seal", "pelican"}

var crew = map[string]character{
	"octopus": {sprite: octoSprite, palette: octoPalette},
	"seal":    {sprite: sealSprite, palette: sealPalette, side: true},
	"pelican": {sprite: pelicanSprite, palette: pelicanPalette, side: true},
}

// SetCharacter swaps who rides the ship and reports whether the name was known.
func (s *Scene) SetCharacter(name string) bool {
	c, ok := crew[name]
	if ok {
		s.char = c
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

/* ---------- pelican ---------- */

var pelicanBody = []string{
	"....ooo........",
	"...oWWWo.......",
	"...oWwkWo......",
	"...oWWWWoYYYYYo",
	"..oWWWWWoyyyyo.",
	".oWWWWWWWoyyo..",
	"oWWGGGWWWWoo...",
	"oWGGGGGWWWo....",
	"oVWGGGGWWVo....",
	".oVVWWWWVo.....",
}

var pelicanLegs = [][]string{
	{"....L..L.......", "...LL.LL......."},
	{"....L..L.......", "....LL.LL......"},
	{"...L....L......", "..............."},
}

func pelicanSprite(f face, frame int, arm bool) []string {
	r := edit(append(append([]string{}, pelicanBody...), pelicanLegs[frame%3]...))
	switch f {
	case eyesClosed:
		r[2][5], r[2][6] = 'k', 'k'
	case eyesHappy:
		r[2][5], r[2][6], r[2][7] = 'k', 'W', 'k'
		r[1][6] = 'k'
	case eyesWorried:
		r[2][5], r[2][6], r[2][7] = 'w', 'w', 'k'
		r[1][5] = 'k'
	}
	if arm {
		r[4][1], r[3][1], r[5][1], r[4][2] = 'G', 'G', 'G', 'G'
		r[2][2] = 'G'
	}
	return join(r)
}

func pelicanPalette(m mood) pixel.Palette {
	return pixel.Palette{
		'o': hex("#2b2f3a"), 'W': tint(m, hex("#f4f3ee")), 'V': tint(m, hex("#c9ccd6")), 'G': tint(m, hex("#9aa6b6")),
		'Y': hex("#ffc04d"), 'y': hex("#ff9440"), 'L': hex("#ff9a3c"), 'k': hex("#141821"), 'w': hex("#ffffff"),
	}
}
