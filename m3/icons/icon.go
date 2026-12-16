// Package icons holds Material Symbols (Outlined, weight 400, optical
// size 24) as vector outlines, plain and filled. The outlines come from
// github.com/google/material-design-icons under the Apache License 2.0;
// gen.go fetches them.
package icons

import (
	"fmt"
	"sync"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/paint/svg"
)

//go:generate go run gen.go

// Icon is a Material Symbol, or an icon of the application's own made
// with FromSVG.
type Icon struct {
	Name           string
	outline, solid string // SVG path data in the 0..960 grid, y from -960
	doc, solidDoc  *svg.Doc
}

// FromSVG makes an icon from SVG documents: outline, and filled for the
// selected state (nil to use outline), drawn fitted into the icon's box.
// currentColor in them is the icon's color, so an icon set made for
// strokes (Lucide, Tabler: stroke="currentColor") or for fills takes the
// color of where it is used.
func FromSVG(name string, outline, filled []byte) (Icon, error) {
	d, err := svg.Parse(outline)
	if err != nil {
		return Icon{}, fmt.Errorf("icons: %s: %w", name, err)
	}
	ic := Icon{Name: name, doc: d}
	if filled != nil {
		if ic.solidDoc, err = svg.Parse(filled); err != nil {
			return Icon{}, fmt.Errorf("icons: %s filled: %w", name, err)
		}
	}
	return ic, nil
}

// Draw draws the icon in the 24×24 box at the origin of l's current
// transform, filled or not, in color c.
func (i Icon) Draw(l *paint.List, filled bool, c paint.Color) {
	if i.doc != nil {
		d := i.doc
		if filled && i.solidDoc != nil {
			d = i.solidDoc
		}
		d.Draw(l, paint.XYWH(0, 0, 24, 24), c)
		return
	}
	if i.IsZero() {
		return
	}
	l.Fill(i.Path(filled), paint.NonZero, paint.Solid(c))
}

// Path returns the outline in a 24×24 box, filled or not.
func (i Icon) Path(filled bool) *paint.Path {
	k := key{i.Name, filled}
	if p, ok := cache.Load(k); ok {
		return p.(*paint.Path)
	}
	d := i.outline
	if filled && i.solid != "" {
		d = i.solid
	}
	p, err := paint.ParseSVGPath(d)
	if err != nil {
		panic("icons: " + i.Name + ": " + err.Error())
	}
	// From the font's grid (960 units, baseline at 0) to 24 px.
	const s = 24.0 / 960
	for j, q := range p.Points {
		p.Points[j] = paint.Pt(q.X*s, (q.Y+960)*s)
	}
	cache.Store(k, p)
	return p
}

// IsZero reports whether i is the zero Icon: no icon.
func (i Icon) IsZero() bool { return i.Name == "" && i.doc == nil }

type key struct {
	name   string
	filled bool
}

var cache sync.Map
