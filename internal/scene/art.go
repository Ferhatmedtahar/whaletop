package scene

import (
	"github.com/Ferhatmedtahar/whaletop/internal/grid"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
)

var hex = grid.Hex

var octoBody = []string{
	".....WWWWW.....",
	"....WWWWWWV....",
	"...oNNNNNNNo...",
	"..oPhhPPPPPPo..",
	"..oPhPPPPPPso..",
	".oPPwkPPPwkPso.",
	".oPPkkPPPkkPso.",
	".oPcPPPkPPPcso.",
	"..oPPPPPPPPso..",
}

var octoLegs = [][]string{
	{
		".PP.PP...PP.PP.",
		"PP..PP...PP..PP",
		"P....PP.PP....P",
	},
	{
		".PP.PP...PP.PP.",
		".PP.P.....P.PP.",
		"..PP.P...P.PP..",
	},
	{
		".PP.PP...PP.PP.",
		"PP...PP.PP...PP",
		"P.............P",
	},
}

var octoArm = []string{"P.", "PP", ".P", ".P", ".P", ".P"}

type mood int

const (
	calm mood = iota
	worried
	busy
	sleepy
	happy
)

var octoPal = map[mood]pixel.Palette{
	calm:    {'P': hex("#ff7b8a"), 'h': hex("#ffb7b2"), 's': hex("#d9506a"), 'o': hex("#4a1830")},
	happy:   {'P': hex("#ff8f73"), 'h': hex("#ffc6a8"), 's': hex("#e0604f"), 'o': hex("#4a1830")},
	worried: {'P': hex("#ff4f63"), 'h': hex("#ff9a9e"), 's': hex("#c22f48"), 'o': hex("#3d0f1f")},
	busy:    {'P': hex("#ff9a5c"), 'h': hex("#ffc89c"), 's': hex("#e0713a"), 'o': hex("#4a2410")},
	sleepy:  {'P': hex("#a184e0"), 'h': hex("#c9b6ff"), 's': hex("#7a5fc0"), 'o': hex("#2a1a4a")},
}

func octoPalette(m mood) pixel.Palette {
	p := pixel.Palette{
		'W': hex("#f4f6fb"), 'V': hex("#c3ccdc"), 'N': hex("#2f4b8f"),
		'w': hex("#ffffff"), 'k': hex("#1d1020"), 'c': hex("#ffc2cf"),
	}
	for k, v := range octoPal[m] {
		p[k] = v
	}
	return p
}

type face int

const (
	eyesOpen face = iota
	eyesClosed
	eyesHappy
	eyesWorried
)

func octoSprite(f face, legs int, arm bool) []string {
	rows := make([][]byte, 0, 12)
	for _, r := range octoBody {
		rows = append(rows, []byte(r))
	}
	for _, r := range octoLegs[legs%len(octoLegs)] {
		rows = append(rows, []byte(r))
	}
	set := func(x, y int, c byte) { rows[y][x] = c }
	switch f {
	case eyesClosed:
		for _, x := range []int{4, 5, 9, 10} {
			set(x, 5, 'P')
			set(x, 6, 'k')
		}
	case eyesHappy:
		for _, e := range []int{4, 9} {
			set(e, 5, 'k')
			set(e+1, 5, 'k')
			set(e, 6, 'P')
			set(e+1, 6, 'P')
			set(e-1, 6, 'k')
			set(e+2, 6, 'k')
		}
	case eyesWorried:
		for _, e := range []int{4, 9} {
			set(e, 5, 'w')
			set(e+1, 5, 'w')
			set(e, 6, 'w')
			set(e+1, 6, 'k')
		}
		set(7, 7, 'k')
		set(7, 8, 'k')
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r)
	}
	if arm {
		for i, r := range octoArm {
			y := 1 + i
			b := []byte(out[y])
			for j := 0; j < 2; j++ {
				if r[j] != '.' {
					b[13+j] = r[j]
				}
			}
			out[y] = string(b)
		}
	}
	return out
}

var glyphs = map[string][]string{
	"Z":     {"####", "..#.", ".#..", "####"},
	"heart": {".#.#.", "#####", ".###.", "..#.."},
	"bang":  {"#", "#", "#", ".", "#"},
}

var (
	boxPalette = []string{"#4f9dde", "#e8a33d", "#5fb878", "#e06c9f", "#d4b84a", "#41b3a3", "#9b7be0", "#e2734a", "#6fa8dc", "#b5c94c"}
	netPalette = []string{"#46c2b0", "#a98bf0", "#f2c14e", "#ef6f6c", "#5aa9e6", "#8bd17c"}
)

// BoxColor gives the i-th container its own color.
func BoxColor(i int) grid.Color { return hex(boxPalette[i%len(boxPalette)]) }

// ColorFor picks a stable color for a name.
func ColorFor(name string, net bool) grid.Color {
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	p := boxPalette
	if net {
		p = netPalette
	}
	return hex(p[h%uint32(len(p))])
}
