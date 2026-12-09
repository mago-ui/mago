package main

// The text field of the ime scene (spike 1.5), shared by every OS. The
// platform adapters feed it: IBus on Linux (ime_linux.go), IMM32 in the Win32
// window, NSTextInputClient in the Cocoa window. It draws committed text, the
// preedit (underlined, with its own caret) and, when the platform hands the
// candidates to the app, a candidate list under the caret.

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

	"github.com/mago-ui/mago/spikes/raster"
)

// textInput is what a window backend talks to when the scene takes text.
// All methods are safe to call from any goroutine.
type textInput interface {
	Commit(s string)
	SetPreedit(s string, cursor int) // cursor is a rune offset in s
	Backspace()
	Clear()
	SetFocused(bool)
	CaretRect() image.Rectangle // in physical pixels, window client coordinates
	// Text and Preedit return the current state (macOS asks for ranges).
	Text() string
	Preedit() string
}

type imeField struct {
	mu        sync.Mutex
	dirty     bool
	text      string // committed text; the caret is at its end
	preedit   string
	preCursor int // rune offset inside preedit
	cands     []string
	labels    []string
	selected  int
	status    string
	focused   bool
	caret     image.Rectangle
	fonts     *fontscan.FontMap
	scene     *raster.Canvas
	w, h      int
	scale     float64
}

// newIMEField loads system fonts with the given fallback chain.
func newIMEField(status string, families []string) (*imeField, error) {
	r := &imeField{dirty: true, selected: -1, status: status}
	fm := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	if err := fm.UseSystemFonts(filepath.Join(cache, "mago-spikes")); err != nil {
		return nil, err
	}
	fm.SetQuery(fontscan.Query{Families: families})
	r.fonts = fm
	return r, nil
}

func (r *imeField) edit(f func()) {
	r.mu.Lock()
	f()
	r.dirty = true
	r.mu.Unlock()
}

func (r *imeField) Commit(s string) { r.edit(func() { r.text += s }) }

func (r *imeField) SetPreedit(s string, cursor int) {
	r.edit(func() { r.preedit, r.preCursor = s, cursor })
}

func (r *imeField) Backspace() {
	r.edit(func() {
		if _, n := utf8.DecodeLastRuneInString(r.text); n > 0 {
			r.text = r.text[:len(r.text)-n]
		}
	})
}

// DeleteAround removes bytes around the caret. The caret is at the end of
// the text, so only before counts; it is widened to a rune boundary.
func (r *imeField) DeleteAround(before, _ int) {
	r.edit(func() {
		cut := max(len(r.text)-before, 0)
		for cut > 0 && !utf8.RuneStart(r.text[cut]) {
			cut--
		}
		r.text = r.text[:cut]
	})
}

func (r *imeField) Clear()             { r.edit(func() { r.text = "" }) }
func (r *imeField) SetFocused(in bool) { r.edit(func() { r.focused = in }) }
func (r *imeField) SetStatus(s string) { r.edit(func() { r.status = s }) }

func (r *imeField) SetCandidates(cands, labels []string, selected int) {
	r.edit(func() { r.cands, r.labels, r.selected = cands, labels, selected })
}

func (r *imeField) CaretRect() image.Rectangle {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.caret
}

func (r *imeField) Text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text
}

func (r *imeField) Preedit() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.preedit
}

func (r *imeField) Invalidate() {
	r.mu.Lock()
	r.dirty = true
	r.mu.Unlock()
}

func (r *imeField) Render(dst []byte, stride, w, h int, scale float64, _ time.Duration, stale []image.Rectangle) []image.Rectangle {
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
func (r *imeField) draw() {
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
	r.caret = raster.R(caretX, baseline-dp(22), dp(2), dp(28)).Pixels()
	if r.focused {
		c.FillRect(r.caret, cPrimary)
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
func (r *imeField) shape(s string, size float64) []shaping.Output {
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

func (r *imeField) width(s string, size float64) float64 {
	w := 0.0
	for _, o := range r.shape(s, size) {
		w += float64(o.Advance) / 64
	}
	return w
}

// textAt draws s with its baseline at y and returns the pen position after it.
func (r *imeField) textAt(c *raster.Canvas, s string, x, y, size float64, col raster.Color) float64 {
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

// runesInUTF16Prefix converts an offset in UTF-16 code units of s to runes.
func runesInUTF16Prefix(s string, units int) int {
	n, u := 0, 0
	for _, r := range s {
		if u >= units {
			break
		}
		if r >= 0x10000 {
			u += 2
		} else {
			u++
		}
		n++
	}
	return n
}
