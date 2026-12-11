package wayland

// The parts of text-input-v3 (zwp_text_input_v3) that need no connection:
// turning a batch of input method events into platform events, and the
// field state into request arguments. Portable, so tested everywhere.

import (
	"image"
	"math"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/platform"
)

// tiBatch collects one input method update until done(serial).
type tiBatch struct {
	preedit       string
	begin, end    int32
	commit        string
	before, after uint32
}

// events returns the batch as platform events, in the order the protocol
// applies them: delete surrounding text, insert the commit, show the new
// preedit. last is the preedit shown before; an update that drops it
// without a commit clears it explicitly.
func (b tiBatch) events(w platform.Window, last string) []platform.Event {
	var out []platform.Event
	if b.before > 0 || b.after > 0 {
		out = append(out, platform.DeleteSurroundingEvent{Window: w, Before: int(b.before), After: int(b.after)})
	}
	if b.commit != "" {
		out = append(out, platform.TextEvent{Window: w, Text: b.commit})
	}
	switch {
	case b.preedit != "":
		start, end := preeditCaret(b.preedit, b.begin, b.end)
		out = append(out, platform.PreeditEvent{Window: w, Text: b.preedit, CaretStart: start, CaretEnd: end})
	case last != "" && b.commit == "":
		out = append(out, platform.PreeditEvent{Window: w})
	}
	return out
}

// preeditCaret checks the protocol's cursor range: byte offsets in s, or
// -1 to hide the cursor (shown at the end then). Mozc sends an empty range
// at the cursor, fcitx5 Pinyin the whole syllable string.
func preeditCaret(s string, begin, end int32) (int, int) {
	n := int32(len(s))
	if begin < 0 || end < 0 || begin > n || end > n || begin > end {
		return len(s), len(s)
	}
	return int(begin), int(end)
}

// trimSurrounding cuts the text to at most limit bytes around the
// selection, on rune boundaries, and returns the cursor and anchor in the
// cut text (the protocol's order).
func trimSurrounding(s string, anchor, cursor, limit int) (string, int, int) {
	anchor, cursor = clamp(anchor, 0, len(s)), clamp(cursor, 0, len(s))
	if len(s) <= limit {
		return s, cursor, anchor
	}
	lo, hi := min(anchor, cursor), max(anchor, cursor)
	if hi-lo > limit { // a huge selection: keep the cursor's end
		if cursor == lo {
			hi = lo
		} else {
			lo = hi
		}
		anchor = cursor
	}
	margin := (limit - (hi - lo)) / 2
	start, end := max(0, lo-margin), min(len(s), hi+margin)
	if end-start < limit { // one side hit the text's edge: give the rest to the other
		if start == 0 {
			end = min(len(s), limit)
		} else {
			start = max(0, len(s)-limit)
		}
	}
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	for end < len(s) && end > start && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[start:end], cursor - start, anchor - start
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// Content hints and purposes (zwp_text_input_v3).
const (
	hintNone          = 0
	hintHiddenText    = 0x40
	hintSensitiveData = 0x80
	hintMultiline     = 0x200

	purposeNormal   = 0
	purposeNumber   = 3
	purposePhone    = 4
	purposeURL      = 5
	purposeEmail    = 6
	purposePassword = 8
)

// contentType returns set_content_type's hint and purpose for a field.
func contentType(k platform.InputKind) (hint, purpose uint32) {
	switch k {
	case platform.InputMultiline:
		return hintMultiline, purposeNormal
	case platform.InputPassword:
		return hintHiddenText | hintSensitiveData, purposePassword
	case platform.InputNumber:
		return hintNone, purposeNumber
	case platform.InputPhone:
		return hintNone, purposePhone
	case platform.InputEmail:
		return hintNone, purposeEmail
	case platform.InputURL:
		return hintNone, purposeURL
	}
	return hintNone, purposeNormal
}

// logicalRect converts a caret rectangle in physical pixels to the
// surface's logical coordinates, covering it.
func logicalRect(r image.Rectangle, scale float64) image.Rectangle {
	if scale <= 0 {
		scale = 1
	}
	return image.Rect(int(math.Floor(float64(r.Min.X)/scale)), int(math.Floor(float64(r.Min.Y)/scale)),
		int(math.Ceil(float64(r.Max.X)/scale)), int(math.Ceil(float64(r.Max.Y)/scale)))
}

// scrollFrame collects wl_pointer axis events until wl_pointer.frame.
type scrollFrame struct {
	source    uint32 // axis_source: 0 wheel, 1 finger, 2 continuous, 3 wheel tilt
	hasSource bool
	value     [2]float64 // logical pixels, vertical then horizontal
	value120  [2]int32   // wheel notches × 120 (seat v8), or discrete steps × 120
	stop      [2]bool
	any       bool
}

// Axis sources.
const (
	sourceWheel  = 0
	sourceFinger = 1
)

// event turns the frame into a scroll event, or reports false if it holds
// nothing. Positive values scroll down and right, as in ScrollEvent.
func (f *scrollFrame) event(w platform.Window, x, y float32, scale float64) (platform.ScrollEvent, bool) {
	if !f.any {
		return platform.ScrollEvent{}, false
	}
	e := platform.ScrollEvent{Window: w, X: x, Y: y}
	wheel := f.hasSource && f.source != sourceFinger && (f.value120[0] != 0 || f.value120[1] != 0)
	if wheel {
		e.Unit = platform.ScrollLines
		e.DY, e.DX = float32(f.value120[0])/120, float32(f.value120[1])/120
	} else {
		e.Unit = platform.ScrollPixels
		e.DY, e.DX = float32(f.value[0]*scale), float32(f.value[1]*scale)
		if f.hasSource && f.source == sourceFinger {
			e.Phase = platform.PhaseUpdate
			if f.stop[0] || f.stop[1] {
				e.Phase = platform.PhaseEnd
			}
		}
	}
	return e, true
}
