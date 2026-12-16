// Package svg reads the part of SVG that logos, illustrations and icon
// sets use, and draws it into a paint.List: paths, rectangles, circles,
// ellipses, lines, polylines and polygons, in groups with transforms,
// filled and stroked in plain colors (currentColor included), with
// opacity, fitted by the viewBox. Gradients, text, masks, filters, CSS
// selectors and references (use) are not read: their shapes are left
// out or drawn in the color they would fall back to.
package svg

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/mago-ui/mago/paint"
)

// Doc is a parsed SVG document. It is immutable and safe to draw from
// many places at once.
type Doc struct {
	// ViewBox is the area of the drawing that fills the box it is drawn
	// into; Width and Height are its intrinsic size, from the root's
	// width and height or the viewBox.
	ViewBox       paint.Rect
	Width, Height float32
	shapes        []shape
}

// paintSpec is how a shape is filled or stroked.
type paintSpec struct {
	set     bool // the attribute was given
	none    bool
	current bool // currentColor
	color   paint.Color
}

type shape struct {
	path    *paint.Path
	xf      paint.Affine
	fill    paintSpec
	stroke  paintSpec
	width   float32
	cap     paint.Cap
	join    paint.Join
	rule    paint.FillRule
	opacity float32 // fill and stroke opacities are folded in below
	fillOp  float32
	strokOp float32
}

// style is what groups pass down to their children.
type style struct {
	fill, stroke    paintSpec
	width           float32
	cap             paint.Cap
	join            paint.Join
	rule            paint.FillRule
	opacity         float32
	fillOp, strokOp float32
	xf              paint.Affine
}

// Parse reads an SVG document.
func Parse(data []byte) (*Doc, error) { return Read(strings.NewReader(string(data))) }

// Read reads an SVG document from r.
func Read(r io.Reader) (*Doc, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	doc := &Doc{}
	root := style{fill: paintSpec{set: true, color: paint.Hex(0x000000)}, stroke: paintSpec{set: true, none: true},
		width: 1, opacity: 1, fillOp: 1, strokOp: 1, xf: paint.Identity}
	stack := []style{root}
	skip := 0 // depth inside elements whose content is not drawn
	seenRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("svg: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if skip > 0 {
				skip++
				continue
			}
			attrs := attrMap(t.Attr)
			st := inherit(stack[len(stack)-1], attrs)
			switch t.Name.Local {
			case "svg":
				if !seenRoot {
					seenRoot = true
					doc.root(attrs)
				}
			case "defs", "clipPath", "mask", "pattern", "symbol", "linearGradient", "radialGradient",
				"filter", "text", "style", "title", "desc", "metadata", "marker":
				skip = 1
				continue
			default:
				if p := shapePath(t.Name.Local, attrs); p != nil {
					doc.shapes = append(doc.shapes, shape{path: p, xf: st.xf, fill: st.fill, stroke: st.stroke,
						width: st.width, cap: st.cap, join: st.join, rule: st.rule, opacity: st.opacity,
						fillOp: st.fillOp, strokOp: st.strokOp})
				}
			}
			stack = append(stack, st)
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if !seenRoot {
		return nil, errors.New("svg: no svg element")
	}
	return doc, nil
}

func attrMap(as []xml.Attr) map[string]string {
	m := make(map[string]string, len(as))
	for _, a := range as {
		m[a.Name.Local] = strings.TrimSpace(a.Value)
	}
	// Properties in style="a: b; c: d" count as attributes.
	for _, decl := range strings.Split(m["style"], ";") {
		if k, v, ok := strings.Cut(decl, ":"); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m
}

// root reads the size and viewBox of the svg element.
func (d *Doc) root(a map[string]string) {
	w, _ := length(a["width"])
	h, _ := length(a["height"])
	if vb := numbers(a["viewBox"]); len(vb) == 4 && vb[2] > 0 && vb[3] > 0 {
		d.ViewBox = paint.XYWH(vb[0], vb[1], vb[2], vb[3])
	} else {
		d.ViewBox = paint.XYWH(0, 0, max(w, 1), max(h, 1))
	}
	if w <= 0 {
		w = d.ViewBox.W()
	}
	if h <= 0 {
		h = d.ViewBox.H()
	}
	d.Width, d.Height = w, h
}

// inherit applies an element's attributes over its parent's style.
func inherit(st style, a map[string]string) style {
	if v, ok := a["fill"]; ok {
		st.fill = parsePaint(v, st.fill)
	}
	if v, ok := a["stroke"]; ok {
		st.stroke = parsePaint(v, st.stroke)
	}
	if v, ok := length(a["stroke-width"]); ok {
		st.width = v
	}
	switch a["stroke-linecap"] {
	case "round":
		st.cap = paint.RoundCap
	case "square":
		st.cap = paint.SquareCap
	case "butt":
		st.cap = paint.ButtCap
	}
	switch a["stroke-linejoin"] {
	case "round":
		st.join = paint.RoundJoin
	case "bevel":
		st.join = paint.BevelJoin
	case "miter":
		st.join = paint.MiterJoin
	}
	switch a["fill-rule"] {
	case "evenodd":
		st.rule = paint.EvenOdd
	case "nonzero":
		st.rule = paint.NonZero
	}
	if v, ok := number(a["opacity"]); ok {
		st.opacity *= clamp01(v)
	}
	if v, ok := number(a["fill-opacity"]); ok {
		st.fillOp = clamp01(v)
	}
	if v, ok := number(a["stroke-opacity"]); ok {
		st.strokOp = clamp01(v)
	}
	if v := a["transform"]; v != "" {
		st.xf = st.xf.Mul(parseTransform(v))
	}
	return st
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// shapePath turns a shape element into a path, or nil.
func shapePath(name string, a map[string]string) *paint.Path {
	f := func(k string) float32 { v, _ := length(a[k]); return v }
	var p paint.Path
	switch name {
	case "path":
		q, err := paint.ParseSVGPath(a["d"])
		if err != nil || q.Empty() {
			return nil
		}
		return q
	case "rect":
		w, h := f("width"), f("height")
		if w <= 0 || h <= 0 {
			return nil
		}
		rx, okx := length(a["rx"])
		ry, oky := length(a["ry"])
		if !okx {
			rx = ry
		}
		if !oky {
			ry = rx
		}
		r := min(rx, ry, w/2, h/2) // one radius: paint's rounded rectangles are circular
		p.RRect(paint.RoundRect(paint.XYWH(f("x"), f("y"), w, h), max(r, 0)))
	case "circle":
		if f("r") <= 0 {
			return nil
		}
		p.Circle(f("cx"), f("cy"), f("r"))
	case "ellipse":
		rx, ry := f("rx"), f("ry")
		if rx <= 0 || ry <= 0 {
			return nil
		}
		p.Ellipse(paint.XYWH(f("cx")-rx, f("cy")-ry, 2*rx, 2*ry))
	case "line":
		p.MoveTo(f("x1"), f("y1")).LineTo(f("x2"), f("y2"))
	case "polyline", "polygon":
		pts := numbers(a["points"])
		if len(pts) < 4 {
			return nil
		}
		p.MoveTo(pts[0], pts[1])
		for i := 2; i+1 < len(pts); i += 2 {
			p.LineTo(pts[i], pts[i+1])
		}
		if name == "polygon" {
			p.Close()
		}
	default:
		return nil
	}
	return &p
}

// Draw draws the document fitted into dst, keeping its proportions and
// centered (as preserveAspectRatio's default, xMidYMid meet), with
// currentColor as current.
func (d *Doc) Draw(l *paint.List, dst paint.Rect, current paint.Color) {
	vb := d.ViewBox
	if vb.W() <= 0 || vb.H() <= 0 || dst.W() <= 0 || dst.H() <= 0 {
		return
	}
	s := min(dst.W()/vb.W(), dst.H()/vb.H())
	tx := dst.X0 + (dst.W()-vb.W()*s)/2 - vb.X0*s
	ty := dst.Y0 + (dst.H()-vb.H()*s)/2 - vb.Y0*s
	fit := paint.Translate(tx, ty).Mul(paint.Scale(s, s))
	for i := range d.shapes {
		sh := &d.shapes[i]
		l.PushTransform(fit.Mul(sh.xf))
		if c, ok := sh.fill.resolve(current); ok {
			l.Fill(sh.path, sh.rule, paint.Solid(withOpacity(c, sh.opacity*sh.fillOp)))
		}
		if c, ok := sh.stroke.resolve(current); ok && sh.width > 0 {
			l.Stroke(sh.path, paint.Stroke{Width: sh.width, Cap: sh.cap, Join: sh.join},
				paint.Solid(withOpacity(c, sh.opacity*sh.strokOp)))
		}
		l.Pop()
	}
}

func (p paintSpec) resolve(current paint.Color) (paint.Color, bool) {
	switch {
	case !p.set || p.none:
		return 0, false
	case p.current:
		return current, true
	}
	return p.color, true
}

// withOpacity scales the alpha of c.
func withOpacity(c paint.Color, a float32) paint.Color {
	if a >= 1 {
		return c
	}
	return c.WithAlpha(float32(c.A()) / 255 * a)
}

// parsePaint reads a fill or stroke value; values it cannot read (a
// gradient url) keep the inherited paint.
func parsePaint(v string, inherited paintSpec) paintSpec {
	switch v = strings.TrimSpace(v); {
	case v == "none" || v == "transparent":
		return paintSpec{set: true, none: true}
	case strings.EqualFold(v, "currentColor"):
		return paintSpec{set: true, current: true}
	case v == "inherit":
		return inherited
	case strings.HasPrefix(v, "url("):
		// A gradient or pattern: its fallback color after the url, if any.
		if i := strings.Index(v, ")"); i >= 0 {
			if rest := strings.TrimSpace(v[i+1:]); rest != "" {
				return parsePaint(rest, inherited)
			}
		}
		return paintSpec{set: true, color: paint.Hex(0x000000)}
	}
	if c, ok := parseColor(v); ok {
		return paintSpec{set: true, color: c}
	}
	return inherited
}

var named = map[string]uint32{
	"black": 0x000000, "white": 0xffffff, "red": 0xff0000, "green": 0x008000, "blue": 0x0000ff,
	"yellow": 0xffff00, "gray": 0x808080, "grey": 0x808080, "orange": 0xffa500, "purple": 0x800080,
	"silver": 0xc0c0c0, "navy": 0x000080, "teal": 0x008080, "maroon": 0x800000, "lime": 0x00ff00,
}

// parseColor reads #rgb, #rrggbb, #rrggbbaa, rgb(r, g, b), rgba(r, g, b,
// a) and a few names.
func parseColor(v string) (paint.Color, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if n, ok := named[v]; ok {
		return paint.Hex(n), true
	}
	if strings.HasPrefix(v, "#") {
		h := v[1:]
		if len(h) == 3 || len(h) == 4 {
			var b strings.Builder
			for _, c := range h {
				b.WriteRune(c)
				b.WriteRune(c)
			}
			h = b.String()
		}
		n, err := strconv.ParseUint(h, 16, 32)
		if err != nil {
			return 0, false
		}
		switch len(h) {
		case 6:
			return paint.Hex(uint32(n)), true
		case 8:
			return paint.RGBA(uint8(n>>24), uint8(n>>16), uint8(n>>8), uint8(n)), true
		}
		return 0, false
	}
	if strings.HasPrefix(v, "rgb") {
		open, close := strings.Index(v, "("), strings.LastIndex(v, ")")
		if open < 0 || close < open {
			return 0, false
		}
		var ch [4]float64
		ch[3] = 1
		parts := strings.FieldsFunc(v[open+1:close], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
		if len(parts) < 3 {
			return 0, false
		}
		for i := 0; i < len(parts) && i < 4; i++ {
			p := parts[i]
			f, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
			if err != nil {
				return 0, false
			}
			if strings.HasSuffix(p, "%") {
				f = f / 100
				if i < 3 {
					f *= 255
				}
			}
			ch[i] = f
		}
		c := func(f float64) uint8 { return uint8(math.Round(min(max(f, 0), 255))) }
		return paint.RGBA(c(ch[0]), c(ch[1]), c(ch[2]), c(ch[3]*255)), true
	}
	return 0, false
}

// parseTransform reads a transform list: matrix, translate, scale,
// rotate, skewX, skewY.
func parseTransform(v string) paint.Affine {
	m := paint.Identity
	for v = strings.TrimSpace(v); v != ""; v = strings.TrimSpace(v) {
		open := strings.Index(v, "(")
		close := strings.Index(v, ")")
		if open < 0 || close < open {
			break
		}
		name := strings.TrimSpace(strings.Trim(v[:open], ","))
		args := numbers(v[open+1 : close])
		v = v[close+1:]
		arg := func(i int, def float32) float32 {
			if i < len(args) {
				return args[i]
			}
			return def
		}
		var t paint.Affine
		switch name {
		case "matrix":
			if len(args) != 6 {
				continue
			}
			t = paint.Affine{A: args[0], B: args[1], C: args[2], D: args[3], E: args[4], F: args[5]}
		case "translate":
			t = paint.Translate(arg(0, 0), arg(1, 0))
		case "scale":
			t = paint.Scale(arg(0, 1), arg(1, arg(0, 1)))
		case "rotate":
			r := paint.Rotate(arg(0, 0) * math.Pi / 180)
			cx, cy := arg(1, 0), arg(2, 0)
			t = paint.Translate(cx, cy).Mul(r).Mul(paint.Translate(-cx, -cy))
		case "skewX":
			t = paint.Affine{A: 1, C: float32(math.Tan(float64(arg(0, 0)) * math.Pi / 180)), D: 1}
		case "skewY":
			t = paint.Affine{A: 1, B: float32(math.Tan(float64(arg(0, 0)) * math.Pi / 180)), D: 1}
		default:
			continue
		}
		m = m.Mul(t)
	}
	return m
}

// numbers reads numbers separated by commas or spaces.
func numbers(s string) []float32 {
	var out []float32
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
		if v, err := strconv.ParseFloat(f, 32); err == nil {
			out = append(out, float32(v))
		}
	}
	return out
}

func number(s string) (float32, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	pct := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 32)
	if err != nil {
		return 0, false
	}
	if pct {
		v /= 100
	}
	return float32(v), true
}

// length reads a length in user units; px and unitless are the same,
// other units are taken as user units too.
func length(s string) (float32, bool) {
	s = strings.TrimSpace(s)
	for _, u := range []string{"px", "pt", "em", "rem", "mm", "cm", "in"} {
		s = strings.TrimSuffix(s, u)
	}
	if s == "" || strings.HasSuffix(s, "%") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 32)
	return float32(v), err == nil
}
