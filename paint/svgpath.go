package paint

import (
	"fmt"
	"math"
	"strconv"
)

// AppendSVG adds the outline of SVG path data (the d attribute: M, L, H,
// V, C, S, Q, T, A and Z, absolute and relative) to p.
func (p *Path) AppendSVG(d string) error {
	s := svgScanner{s: d}
	var cur, start, lastCtrl Point
	var lastCmd byte
	cmd := byte(0)
	for {
		s.skipSpace()
		if s.done() {
			return nil
		}
		if c := s.s[s.i]; isSVGCommand(c) {
			cmd = c
			s.i++
		} else if cmd == 0 {
			return fmt.Errorf("svg path: %q: expected a command at %d", d, s.i)
		}
		rel := cmd >= 'a'
		up := cmd &^ 0x20 // upper case
		if lastCmd == 0 && up != 'M' {
			return fmt.Errorf("svg path: %q: must start with a move-to", d)
		}
		abs := func(x, y float32) Point {
			if rel {
				return Point{cur.X + x, cur.Y + y}
			}
			return Point{x, y}
		}
		switch up {
		case 'Z':
			p.Close()
			cur = start
			cmd = 0 // Z takes no numbers to repeat with
		case 'M':
			x, y, err := s.pair()
			if err != nil {
				return err
			}
			cur = abs(x, y)
			start = cur
			p.MoveTo(cur.X, cur.Y)
			// Further pairs are implicit line-tos.
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			x, y, err := s.pair()
			if err != nil {
				return err
			}
			cur = abs(x, y)
			p.LineTo(cur.X, cur.Y)
		case 'H':
			x, err := s.number()
			if err != nil {
				return err
			}
			if rel {
				x += cur.X
			}
			cur.X = x
			p.LineTo(cur.X, cur.Y)
		case 'V':
			y, err := s.number()
			if err != nil {
				return err
			}
			if rel {
				y += cur.Y
			}
			cur.Y = y
			p.LineTo(cur.X, cur.Y)
		case 'C', 'S':
			var c1 Point
			if up == 'S' {
				c1 = cur
				if lastCmd == 'C' || lastCmd == 'S' {
					c1 = Point{2*cur.X - lastCtrl.X, 2*cur.Y - lastCtrl.Y}
				}
			} else {
				x, y, err := s.pair()
				if err != nil {
					return err
				}
				c1 = abs(x, y)
			}
			x2, y2, err := s.pair()
			if err != nil {
				return err
			}
			x, y, err := s.pair()
			if err != nil {
				return err
			}
			c2, end := abs(x2, y2), abs(x, y)
			p.CubeTo(c1.X, c1.Y, c2.X, c2.Y, end.X, end.Y)
			cur, lastCtrl = end, c2
		case 'Q', 'T':
			var c Point
			if up == 'T' {
				c = cur
				if lastCmd == 'Q' || lastCmd == 'T' {
					c = Point{2*cur.X - lastCtrl.X, 2*cur.Y - lastCtrl.Y}
				}
			} else {
				x, y, err := s.pair()
				if err != nil {
					return err
				}
				c = abs(x, y)
			}
			x, y, err := s.pair()
			if err != nil {
				return err
			}
			end := abs(x, y)
			p.QuadTo(c.X, c.Y, end.X, end.Y)
			cur, lastCtrl = end, c
		case 'A':
			rx, ry, err := s.pair()
			if err != nil {
				return err
			}
			rot, err := s.number()
			if err != nil {
				return err
			}
			large, err := s.flag()
			if err != nil {
				return err
			}
			sweep, err := s.flag()
			if err != nil {
				return err
			}
			x, y, err := s.pair()
			if err != nil {
				return err
			}
			end := abs(x, y)
			p.svgArc(cur, end, rx, ry, rot, large, sweep)
			cur = end
		}
		lastCmd = up
	}
}

// ParseSVGPath returns the path of SVG path data.
func ParseSVGPath(d string) (*Path, error) {
	p := &Path{}
	if err := p.AppendSVG(d); err != nil {
		return nil, err
	}
	return p, nil
}

func isSVGCommand(c byte) bool {
	switch c &^ 0x20 {
	case 'M', 'L', 'H', 'V', 'C', 'S', 'Q', 'T', 'A', 'Z':
		return true
	}
	return false
}

// svgArc adds an elliptical arc from a to b as cubic curves (SVG 1.1,
// appendix F.6.5 and F.6.6).
func (p *Path) svgArc(a, b Point, rx, ry, rotDeg float32, large, sweep bool) {
	if a == b {
		return
	}
	if rx == 0 || ry == 0 {
		p.LineTo(b.X, b.Y)
		return
	}
	x1, y1, x2, y2 := float64(a.X), float64(a.Y), float64(b.X), float64(b.Y)
	rX, rY := math.Abs(float64(rx)), math.Abs(float64(ry))
	phi := float64(rotDeg) * math.Pi / 180
	cphi, sphi := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	x1p := cphi*dx + sphi*dy
	y1p := -sphi*dx + cphi*dy
	// Scale the radii up if they cannot reach.
	if l := x1p*x1p/(rX*rX) + y1p*y1p/(rY*rY); l > 1 {
		l = math.Sqrt(l)
		rX, rY = rX*l, rY*l
	}
	num := rX*rX*rY*rY - rX*rX*y1p*y1p - rY*rY*x1p*x1p
	den := rX*rX*y1p*y1p + rY*rY*x1p*x1p
	k := math.Sqrt(math.Max(num, 0) / den)
	if large == sweep {
		k = -k
	}
	cxp, cyp := k*rX*y1p/rY, -k*rY*x1p/rX
	cx := cphi*cxp - sphi*cyp + (x1+x2)/2
	cy := sphi*cxp + cphi*cyp + (y1+y2)/2
	angle := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	t1 := angle(1, 0, (x1p-cxp)/rX, (y1p-cyp)/rY)
	dt := angle((x1p-cxp)/rX, (y1p-cyp)/rY, (-x1p-cxp)/rX, (-y1p-cyp)/rY)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt)/(math.Pi/2) - 1e-9))
	step := dt / float64(n)
	h := 4.0 / 3.0 * math.Tan(step/4)
	pt := func(t float64) (float64, float64) {
		ex, ey := rX*math.Cos(t), rY*math.Sin(t)
		return cx + cphi*ex - sphi*ey, cy + sphi*ex + cphi*ey
	}
	deriv := func(t float64) (float64, float64) {
		ex, ey := -rX*math.Sin(t), rY*math.Cos(t)
		return cphi*ex - sphi*ey, sphi*ex + cphi*ey
	}
	t := t1
	for i := range n {
		u := t + step
		px, py := pt(t)
		qx, qy := pt(u)
		if i == n-1 {
			qx, qy = x2, y2 // land exactly on the end point
		}
		d1x, d1y := deriv(t)
		d2x, d2y := deriv(u)
		p.CubeTo(float32(px+h*d1x), float32(py+h*d1y), float32(qx-h*d2x), float32(qy-h*d2y), float32(qx), float32(qy))
		t = u
	}
}

type svgScanner struct {
	s string
	i int
}

func (s *svgScanner) done() bool { return s.i >= len(s.s) }

func (s *svgScanner) skipSpace() {
	for s.i < len(s.s) {
		switch s.s[s.i] {
		case ' ', '\t', '\n', '\r', ',':
			s.i++
		default:
			return
		}
	}
}

// number reads a number; "1.5.5" is two numbers and "1-2" too.
func (s *svgScanner) number() (float32, error) {
	s.skipSpace()
	start := s.i
	if s.i < len(s.s) && (s.s[s.i] == '-' || s.s[s.i] == '+') {
		s.i++
	}
	dot, digits := false, false
	for s.i < len(s.s) {
		c := s.s[s.i]
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' && !dot:
			dot = true
		case (c == 'e' || c == 'E') && digits:
			s.i++
			if s.i < len(s.s) && (s.s[s.i] == '-' || s.s[s.i] == '+') {
				s.i++
			}
			for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
				s.i++
			}
			return s.parse(start)
		default:
			if !digits {
				return 0, fmt.Errorf("svg path: %q: expected a number at %d", s.s, start)
			}
			return s.parse(start)
		}
		s.i++
	}
	if !digits {
		return 0, fmt.Errorf("svg path: %q: expected a number at %d", s.s, start)
	}
	return s.parse(start)
}

func (s *svgScanner) parse(start int) (float32, error) {
	v, err := strconv.ParseFloat(s.s[start:s.i], 32)
	if err != nil {
		return 0, fmt.Errorf("svg path: %w", err)
	}
	return float32(v), nil
}

func (s *svgScanner) pair() (float32, float32, error) {
	x, err := s.number()
	if err != nil {
		return 0, 0, err
	}
	y, err := s.number()
	return x, y, err
}

// flag reads an arc flag: a single 0 or 1, which may touch what follows.
func (s *svgScanner) flag() (bool, error) {
	s.skipSpace()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		s.i++
		return s.s[s.i-1] == '1', nil
	}
	return false, fmt.Errorf("svg path: %q: expected a flag at %d", s.s, s.i)
}
