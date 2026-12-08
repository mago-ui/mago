package main

// Spike 1.5 scene: a text field fed by an input method through IBus.
//
//	go run ./window -scene ime          # F1 English, F2 Japanese (anthy), F3 Chinese (libpinyin)
//
// Keys go to IBus first; what it does not consume is handled by the field.
// The context has the LookupTable capability, so the candidates come to the
// app and are drawn next to the caret, in the app's own style.

import (
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/mago-ui/mago/spikes/ime/ibus"
	"github.com/mago-ui/mago/spikes/raster"
)

func init() {
	extraScenes["ime"] = func(o options) (renderer, error) { return newIMERenderer(o) }
}

// keyHandler is implemented by renderers that take keyboard input.
type keyHandler interface {
	Key(evdev uint32, pressed bool, mods uint32)
	Focus(in bool)
}

var engines = []struct{ name, label string }{
	{"xkb:us::eng", "English"},
	{"anthy", "日本語 (anthy)"},
	{"libpinyin", "中文 (libpinyin)"},
}

type imeRenderer struct {
	mu         sync.Mutex
	dirty      bool
	text       string // committed text; the caret is at its end
	preedit    string
	preCursor  int // rune offset inside preedit
	cands      []string
	labels     []string
	selected   int
	engine     int
	status     string
	focused    bool
	mods       uint32
	ctx        *ibus.Context
	daemon     *ibus.Daemon
	fonts      *fontscan.FontMap
	scene      *raster.Canvas
	w, h       int
	scale      float64
	lastCommit time.Duration
}

func newIMERenderer(o options) (*imeRenderer, error) {
	r := &imeRenderer{dirty: true, selected: -1, status: "подключаюсь к IBus…"}
	fm := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	if err := fm.UseSystemFonts(filepath.Join(cache, "mago-spikes")); err != nil {
		return nil, err
	}
	fm.SetQuery(fontscan.Query{Families: []string{"Noto Sans", "Noto Sans CJK JP", "Noto Sans CJK SC", "sans-serif"}})
	r.fonts = fm
	go r.connect(o.ibus)
	return r, nil
}

// connect uses the session's IBus when one runs, else a private daemon.
func (r *imeRenderer) connect(mode string) {
	addr, err := ibus.Address()
	if mode == "private" || (mode == "auto" && err != nil) {
		eventf("ime: starting a private ibus-daemon")
		d, err := ibus.StartPrivate()
		if err != nil {
			r.setStatus("IBus недоступен: " + err.Error())
			return
		}
		r.daemon, addr = d, d.Address
	} else if err != nil {
		r.setStatus("IBus недоступен: " + err.Error())
		return
	}
	c, err := ibus.Dial(addr)
	if err != nil {
		r.setStatus("IBus: " + err.Error())
		return
	}
	ctx, err := c.NewContext("mago-spike", ibus.CapPreeditText|ibus.CapLookupTable|ibus.CapFocus)
	if err != nil {
		r.setStatus("IBus: " + err.Error())
		return
	}
	ctx.FocusIn()
	r.mu.Lock()
	r.ctx = ctx
	r.mu.Unlock()
	eventf("ime: connected to %s", addr)
	r.switchEngine(1)
	for ev := range ctx.Events {
		r.mu.Lock()
		switch ev.Kind {
		case ibus.Commit:
			r.text += ev.Text
			eventf("ime: commit %q", ev.Text)
		case ibus.Preedit:
			if ev.Visible {
				r.preedit, r.preCursor = ev.Text, ev.Cursor
			} else {
				r.preedit, r.preCursor = "", 0
			}
		case ibus.Candidates:
			if ev.Visible {
				r.cands, r.labels, r.selected = ev.Candidates, ev.Labels, ev.Selected
			} else {
				r.cands, r.labels, r.selected = nil, nil, -1
			}
		case ibus.ForwardKey:
			if ev.State&ibus.ReleaseMask == 0 {
				r.applyKey(ev.Keyval)
			}
		}
		r.dirty = true
		r.mu.Unlock()
	}
}

func (r *imeRenderer) setStatus(s string) {
	r.mu.Lock()
	r.status, r.dirty = s, true
	r.mu.Unlock()
	eventf("ime: %s", s)
}

func (r *imeRenderer) switchEngine(i int) {
	r.mu.Lock()
	ctx := r.ctx
	r.mu.Unlock()
	if ctx == nil {
		return
	}
	r.setStatus("включаю " + engines[i].label + "…")
	if err := ctx.SetEngine(engines[i].name); err != nil {
		r.setStatus("движок " + engines[i].name + ": " + err.Error())
		return
	}
	r.mu.Lock()
	r.engine = i
	r.mu.Unlock()
	r.setStatus("F1 English · F2 日本語 · F3 中文 — сейчас: " + engines[i].label)
}

func (r *imeRenderer) Focus(in bool) {
	r.mu.Lock()
	r.focused, r.dirty = in, true
	ctx := r.ctx
	r.mu.Unlock()
	if ctx != nil {
		if in {
			ctx.FocusIn()
		} else {
			ctx.FocusOut()
		}
	}
}

// Key gets evdev key codes from the window. The mapping to keysyms is a
// fixed US layout: real code needs xkb keymap parsing (see README).
func (r *imeRenderer) Key(code uint32, pressed bool, mods uint32) {
	r.mu.Lock()
	r.mods = mods
	ctx := r.ctx
	r.mu.Unlock()
	if pressed && code >= 59 && code <= 61 { // F1..F3
		go r.switchEngine(int(code - 59))
		return
	}
	sym := keysym(code, mods&1 != 0)
	if sym == 0 {
		return
	}
	state := mods & 0x5 // shift, control
	if !pressed {
		state |= ibus.ReleaseMask
	}
	if ctx != nil {
		if handled, err := ctx.ProcessKeyEvent(sym, code, state); err == nil && handled {
			return
		}
	}
	if pressed {
		r.mu.Lock()
		r.applyKey(sym)
		r.dirty = true
		r.mu.Unlock()
	}
}

// applyKey edits the field for keys the input method passed through.
func (r *imeRenderer) applyKey(sym uint32) {
	switch {
	case sym == 0xff08: // BackSpace
		if _, n := utf8.DecodeLastRuneInString(r.text); n > 0 {
			r.text = r.text[:len(r.text)-n]
		}
	case sym == 0xff1b: // Escape
		r.text = ""
	case sym >= 0x20 && sym < 0x7f:
		r.text += string(rune(sym))
	}
}

const (
	kReturn, kBackSpace, kEscape, kTab = 0xff0d, 0xff08, 0xff1b, 0xff09
	kLeft, kUp, kRight, kDown          = 0xff51, 0xff52, 0xff53, 0xff54
)

func keysym(code uint32, shift bool) uint32 {
	rows := []struct {
		first uint32
		lower string
		upper string
	}{
		{2, "1234567890-=", "!@#$%^&*()_+"},
		{16, "qwertyuiop[]", "QWERTYUIOP{}"},
		{30, "asdfghjkl;'`", "ASDFGHJKL:\"~"},
		{43, "\\zxcvbnm,./", "|ZXCVBNM<>?"},
	}
	for _, row := range rows {
		if code >= row.first && code < row.first+uint32(len(row.lower)) {
			s := row.lower
			if shift {
				s = row.upper
			}
			return uint32(s[code-row.first])
		}
	}
	switch code {
	case 57:
		return ' '
	case 28, 96:
		return kReturn
	case 14:
		return kBackSpace
	case 1:
		return kEscape
	case 15:
		return kTab
	case 105:
		return kLeft
	case 103:
		return kUp
	case 106:
		return kRight
	case 108:
		return kDown
	}
	return 0
}

func (r *imeRenderer) Invalidate() {
	r.mu.Lock()
	r.dirty = true
	r.mu.Unlock()
}

func (r *imeRenderer) Render(dst []byte, stride, w, h int, scale float64, _ time.Duration, stale []image.Rectangle) []image.Rectangle {
	r.mu.Lock()
	defer r.mu.Unlock()
	full := image.Rect(0, 0, w, h)
	resized := r.scene == nil || r.w != w || r.h != h || r.scale != scale
	if resized {
		r.scene, r.w, r.h, r.scale = raster.NewCanvas(w, h), w, h, scale
		r.dirty = true
	}
	if r.dirty {
		r.draw()
		r.dirty = false
		copy(dst, r.scene.Bytes())
		return []image.Rectangle{full}
	}
	if len(stale) > 0 { // this swap buffer is older than the last frame
		copy(dst, r.scene.Bytes())
	}
	return nil
}

var (
	cBg       = raster.Hex(0xFEF7FF)
	cField    = raster.Hex(0xF3EDF7)
	cInk      = raster.Hex(0x1D1B20)
	cInkV     = raster.Hex(0x49454F)
	cPrimary  = raster.Hex(0x6750A4)
	cMenu     = raster.Hex(0xF3EDF7)
	cSelected = raster.Hex(0xE8DEF8)
)

// draw paints the whole scene; caller holds r.mu.
func (r *imeRenderer) draw() {
	c := r.scene
	dp := func(v float64) float64 { return v * r.scale }
	c.FillRect(image.Rect(0, 0, r.w, r.h), cBg)
	r.textAt(c, "Поле ввода с IME (spike 1.5)", dp(24), dp(40), dp(20), cInk)
	r.textAt(c, r.status, dp(24), dp(68), dp(13), cInkV)

	field := raster.R(dp(24), dp(92), float64(r.w)-dp(48), dp(64))
	c.RoundRect(field, dp(8), cField)
	underline := cInkV
	if r.focused {
		underline = cPrimary
	}
	c.FillRect(raster.R(field.X0, field.Y1-dp(2), field.X1-field.X0, dp(2)).Pixels(), underline)

	size := dp(22)
	baseline := field.Y0 + dp(40)
	x := field.X0 + dp(16)
	x = r.textAt(c, r.text, x, baseline, size, cInk)
	caretX := x
	if r.preedit != "" {
		pre := []rune(r.preedit)
		before := string(pre[:min(r.preCursor, len(pre))])
		end := r.textAt(c, r.preedit, x, baseline, size, cPrimary)
		c.FillRect(raster.R(x, baseline+dp(5), end-x, dp(2)).Pixels(), cPrimary) // preedit underline
		caretX = x + r.width(before, size)
	}
	if r.focused {
		c.FillRect(raster.R(caretX, baseline-dp(22), dp(2), dp(28)).Pixels(), cPrimary)
	}

	if len(r.cands) > 0 { // candidate list right under the caret
		row := dp(36)
		wmax := 0.0
		for _, cand := range r.cands {
			wmax = max(wmax, r.width(cand, dp(18)))
		}
		box := raster.R(caretX-dp(8), field.Y1+dp(6), wmax+dp(56), row*float64(len(r.cands))+dp(8))
		if box.X1 > float64(r.w)-dp(8) {
			box = box.Offset(float64(r.w)-dp(8)-box.X1, 0)
		}
		c.Shadow(box.Offset(0, dp(2)), dp(8), dp(6), raster.Color(0xFF000000).Alpha(0.2))
		c.RoundRect(box, dp(8), cMenu)
		for i, cand := range r.cands {
			y := box.Y0 + dp(4) + float64(i)*row
			if i == r.selected {
				c.RoundRect(raster.R(box.X0+dp(4), y, box.X1-box.X0-dp(8), row), dp(6), cSelected)
			}
			label := string(rune('1' + i))
			if i < len(r.labels) && r.labels[i] != "" {
				label = strings.TrimSuffix(r.labels[i], ".")
			}
			r.textAt(c, label, box.X0+dp(12), y+dp(25), dp(13), cInkV)
			r.textAt(c, cand, box.X0+dp(36), y+dp(25), dp(18), cInk)
		}
	}
}

// shape lays out one line with font fallback (Latin, then CJK).
func (r *imeRenderer) shape(s string, size float64) []shaping.Output {
	if s == "" {
		return nil
	}
	text := []rune(s)
	in := shaping.Input{Text: text, RunEnd: len(text), Direction: di.DirectionLTR,
		Size: fixed.Int26_6(size * 64), Language: language.NewLanguage("ja")}
	var seg shaping.Segmenter
	var shaper shaping.HarfbuzzShaper
	var outs []shaping.Output
	for _, run := range seg.Split(in, r.fonts) {
		regularWeight(run.Face)
		outs = append(outs, shaper.Shape(run))
	}
	return outs
}

// regularWeight sets wght=400 on single-axis variable fonts (Noto Sans CJK
// VF defaults to its thinnest instance). go-text has no public API to list
// a font's axes, so a wrong axis count is caught as a panic and ignored.
func regularWeight(f *font.Face) {
	if len(f.Coords()) > 0 {
		return
	}
	defer func() { recover() }()
	f.SetCoords(f.Font.NormalizeVariations([]float32{400}))
}

func (r *imeRenderer) width(s string, size float64) float64 {
	w := 0.0
	for _, o := range r.shape(s, size) {
		w += float64(o.Advance) / 64
	}
	return w
}

// textAt draws s with its baseline at y and returns the pen position after it.
func (r *imeRenderer) textAt(c *raster.Canvas, s string, x, y, size float64, col raster.Color) float64 {
	var z vector.Rasterizer
	for _, run := range r.shape(s, size) {
		scale := float32(float64(run.Size)/64) / float32(run.Face.Upem())
		for _, g := range run.Glyphs {
			gx, gy := float32(x)+float32(g.XOffset)/64, float32(y)-float32(g.YOffset)/64
			if o, ok := run.Face.GlyphData(g.GlyphID).(font.GlyphOutline); ok && len(o.Segments) > 0 {
				fillGlyph(c, &z, o, gx, gy, scale, col)
			}
			x += float64(g.Advance) / 64
		}
	}
	return x
}

func fillGlyph(c *raster.Canvas, z *vector.Rasterizer, o font.GlyphOutline, x, y, scale float32, col raster.Color) {
	minX, minY, maxX, maxY := float32(1e9), float32(1e9), float32(-1e9), float32(-1e9)
	for _, s := range o.Segments {
		for _, p := range s.ArgsSlice() {
			px, py := x+p.X*scale, y-p.Y*scale
			minX, maxX, minY, maxY = min(minX, px), max(maxX, px), min(minY, py), max(maxY, py)
		}
	}
	b := image.Rect(int(minX)-1, int(minY)-1, int(maxX)+2, int(maxY)+2)
	if b.Empty() || !b.Overlaps(c.Clip) {
		return
	}
	z.Reset(b.Dx(), b.Dy())
	tr := func(p ot.SegmentPoint) (float32, float32) {
		return x + p.X*scale - float32(b.Min.X), y - p.Y*scale - float32(b.Min.Y)
	}
	open := false
	for _, s := range o.Segments {
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if open {
				z.ClosePath()
			}
			z.MoveTo(tr(s.Args[0]))
			open = true
		case ot.SegmentOpLineTo:
			z.LineTo(tr(s.Args[0]))
		case ot.SegmentOpQuadTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			z.QuadTo(x1, y1, x2, y2)
		case ot.SegmentOpCubeTo:
			x1, y1 := tr(s.Args[0])
			x2, y2 := tr(s.Args[1])
			x3, y3 := tr(s.Args[2])
			z.CubeTo(x1, y1, x2, y2, x3, y3)
		}
	}
	z.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, b.Dx(), b.Dy()))
	z.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	c.Mask(mask, b.Min.X, b.Min.Y, col)
}

func (r *imeRenderer) Close() {
	r.mu.Lock()
	d := r.daemon
	r.mu.Unlock()
	if d != nil {
		d.Stop()
	}
}
