package app

import "github.com/Ferhatmedtahar/whaletop/internal/grid"

var (
	cFg     = grid.Hex("#c5cdd6")
	cBright = grid.Hex("#e6edf3")
	cDim    = grid.Hex("#6b7683")
	cFaint  = grid.Hex("#3a4552")
	cGreen  = grid.Hex("#7ee0a1")
	cRed    = grid.Hex("#ff6b6b")
	cAmber  = grid.Hex("#ffc861")
	cBlue   = grid.Hex("#6cb6ff")
	cCoral  = grid.Hex("#ff7b8a")
	cPanel  = grid.Hex("#141c24")
	cSel    = grid.Hex("#22313f")
	cHover  = grid.Hex("#1a2631")
)

func st(fg grid.Color) grid.Style { return grid.Style{Fg: fg} }
