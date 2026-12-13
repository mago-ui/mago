package paint

// Stroke describes how a path is outlined.
type Stroke struct {
	Width float32
	Cap   Cap
	Join  Join
	// MiterLimit is the longest miter, in stroke widths, before a miter
	// join turns into a bevel. Zero means 4, the SVG default.
	MiterLimit float32
	// Dash alternates dash and gap lengths in user space; nil draws a
	// solid line. An odd count is repeated to make it even.
	Dash       []float32
	DashOffset float32
}

// Cap is the shape at the ends of open subpaths.
type Cap uint8

// Caps.
const (
	ButtCap Cap = iota
	RoundCap
	SquareCap
)

// Join is the shape at corners.
type Join uint8

// Joins.
const (
	MiterJoin Join = iota
	RoundJoin
	BevelJoin
)

// Miter returns the miter limit with the default applied.
func (s Stroke) Miter() float32 {
	if s.MiterLimit <= 0 {
		return 4
	}
	return max(s.MiterLimit, 1)
}

// reach returns how far, in user units, the outline can extend from the
// path's points.
func (s Stroke) reach() float32 {
	hw := s.Width / 2
	k := float32(1.4143) // square caps reach diagonally
	if s.Join == MiterJoin {
		k = max(k, s.Miter())
	}
	return hw * k
}
