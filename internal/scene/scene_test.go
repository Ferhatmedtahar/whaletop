package scene

import (
	"testing"

	"github.com/Ferhatmedtahar/whaletop/internal/docker"
	"github.com/Ferhatmedtahar/whaletop/internal/pixel"
)

func TestDrawStaysInside(t *testing.T) {
	for i, w := range []int{60, 100, 200} {
		s := New()
		s.SetCharacter(Crew[i%len(Crew)])
		in := Input{Flags: []Flag{{"app", ColorFor("app", true)}}, Barrels: []string{"data"}}
		for i := 0; i < 9; i++ {
			in.Boxes = append(in.Boxes, Box{ID: string(rune('a' + i)), Color: BoxColor(i), State: docker.State(i % 6)})
		}
		c := pixel.New(w, Height)
		for i := 0; i < 120; i++ {
			s.Step(1.0/15, in, w)
			for _, r := range s.Draw(c, in) {
				if r.X0 < -1 || r.X1 > w {
					t.Fatalf("width %d: region %+v outside the canvas", w, r)
				}
			}
		}
	}
}

func TestCrewSprites(t *testing.T) {
	for _, name := range Crew {
		ch := crew[name]
		for f := eyesOpen; f <= eyesWorried; f++ {
			for frame := 0; frame < 3; frame++ {
				for _, arm := range []bool{false, true} {
					rows := ch.sprite(f, frame, arm)
					pal := ch.palette(calm)
					for _, r := range rows {
						if len(r) != len(rows[0]) {
							t.Fatalf("%s: row %q is %d wide", name, r, len(r))
						}
						for _, k := range []byte(r) {
							if _, ok := pal[k]; !ok && k != '.' {
								t.Fatalf("%s: no color for %q", name, k)
							}
						}
					}
				}
			}
		}
	}
}
