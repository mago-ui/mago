package terminal

import (
	"math"

	"github.com/mago-ui/mago/paint"
)

// boxLines gives the line drawing characters the view draws itself, so
// that borders meet across cells whatever the font: the weight of the
// line from the middle up, right, down and left (1 light, 2 heavy).
var boxLines = map[rune][4]uint8{
	'─': {0, 1, 0, 1}, '━': {0, 2, 0, 2}, '│': {1, 0, 1, 0}, '┃': {2, 0, 2, 0},
	'┌': {0, 1, 1, 0}, '┐': {0, 0, 1, 1}, '└': {1, 1, 0, 0}, '┘': {1, 0, 0, 1},
	'├': {1, 1, 1, 0}, '┤': {1, 0, 1, 1}, '┬': {0, 1, 1, 1}, '┴': {1, 1, 0, 1}, '┼': {1, 1, 1, 1},
	'┏': {0, 2, 2, 0}, '┓': {0, 0, 2, 2}, '┗': {2, 2, 0, 0}, '┛': {2, 0, 0, 2},
	'┣': {2, 2, 2, 0}, '┫': {2, 0, 2, 2}, '┳': {0, 2, 2, 2}, '┻': {2, 2, 0, 2}, '╋': {2, 2, 2, 2},
	'╭': {0, 1, 1, 0}, '╮': {0, 0, 1, 1}, '╯': {1, 0, 0, 1}, '╰': {1, 1, 0, 0},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
}

// isBox reports whether the view draws r itself.
func isBox(r rune) bool {
	_, ok := boxLines[r]
	return ok || r >= 0x2580 && r <= 0x2593
}

// drawBox draws box character r in the cell at (x, 0) of w×h.
func drawBox(l *paint.List, r rune, x, w, h float32, c paint.Color) {
	fill := func(x0, y0, x1, y1 float32, col paint.Color) {
		l.FillRect(paint.Rect{X0: x + x0, Y0: y0, X1: x + x1, Y1: y1}, paint.Solid(col))
	}
	if lines, ok := boxLines[r]; ok {
		light := float32(math.Max(1, math.Round(float64(w)/8)))
		cx, cy := float32(math.Floor(float64(w/2))), float32(math.Floor(float64(h/2)))
		thick := func(weight uint8) float32 { return light * float32(weight) }
		// Each arm runs from the middle to its edge, overlapping the
		// middle by half the widest crossing line.
		half := max(thick(lines[0]), thick(lines[1]), thick(lines[2]), thick(lines[3])) / 2
		if t := thick(lines[0]); t > 0 {
			fill(cx-t/2, 0, cx+t/2, cy+half, c)
		}
		if t := thick(lines[1]); t > 0 {
			fill(cx-half, cy-t/2, w, cy+t/2, c)
		}
		if t := thick(lines[2]); t > 0 {
			fill(cx-t/2, cy-half, cx+t/2, h, c)
		}
		if t := thick(lines[3]); t > 0 {
			fill(0, cy-t/2, cx+half, cy+t/2, c)
		}
		return
	}
	switch r {
	case '█':
		fill(0, 0, w, h, c)
	case '▀':
		fill(0, 0, w, h/2, c)
	case '▄':
		fill(0, h/2, w, h, c)
	case '▌':
		fill(0, 0, w/2, h, c)
	case '▐':
		fill(w/2, 0, w, h, c)
	case '░':
		fill(0, 0, w, h, c.WithAlpha(0.25))
	case '▒':
		fill(0, 0, w, h, c.WithAlpha(0.5))
	case '▓':
		fill(0, 0, w, h, c.WithAlpha(0.75))
	default:
		// Other block elements: eighths from the bottom (▁–▇) and the
		// left (▉–▏).
		switch {
		case r >= '▁' && r <= '▇':
			f := float32(r-'▁'+1) / 8
			fill(0, h*(1-f), w, h, c)
		case r >= '▉' && r <= '▏':
			f := float32('▏'-r+1) / 8
			fill(0, 0, w*f, h, c)
		}
	}
}
