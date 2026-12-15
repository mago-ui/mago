package text

// Weight is a font weight, 100 (thin) to 900 (black).
type Weight float32

// Common weights.
const (
	Thin     Weight = 100
	Light    Weight = 300
	Regular  Weight = 400
	Medium   Weight = 500
	SemiBold Weight = 600
	Bold     Weight = 700
	Black    Weight = 900
)

// Style is how text looks.
type Style struct {
	// Family is the preferred family; the fallback chain follows it. Empty
	// uses the chain alone, whose first family is the OS UI font.
	Family string
	// Size is the font size in pixels per em.
	Size   float32
	Weight Weight // 0 means Regular
	Italic bool
	// LineHeight is the distance between baselines in pixels. 0 uses the
	// primary font's ascent + descent + line gap. With a fixed height
	// every line gets exactly that height, as in CSS, whatever fonts it
	// falls back to; the extra space is split above and below.
	LineHeight float32
	// Language is a BCP 47 tag for shaping (language-specific forms).
	Language string
	// Tracking is extra space after each character, in pixels (letter
	// spacing): M3's type scale gives every style its own. Cursive
	// scripts (Arabic, Syriac, Mongolian, N'Ko) keep theirs joined and
	// get none.
	Tracking float32
}

func (s *Style) weight() Weight {
	if s.Weight <= 0 {
		return Regular
	}
	return min(max(s.Weight, 1), 1000)
}

// Direction is a paragraph's base direction.
type Direction uint8

// Directions. Auto takes the direction of the first strong character of
// the text (rule P2 of the Unicode bidi algorithm), LTR if there is none.
const (
	Auto Direction = iota
	LTR
	RTL
)

// Align places lines horizontally.
type Align uint8

// Alignments. Start and End follow the paragraph direction.
const (
	Start Align = iota
	End
	Left
	Right
	Center
)

// Params are the layout parameters.
type Params struct {
	Style
	// Width wraps lines at this many pixels; 0 does not wrap.
	Width float32
	// MaxLines limits the line count; 0 means no limit. With Ellipsis
	// the last line ends in "…" when text is cut.
	MaxLines  int
	Ellipsis  bool
	Align     Align
	Direction Direction
}
