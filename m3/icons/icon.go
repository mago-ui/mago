// Package icons holds Material Symbols (Outlined, weight 400, optical
// size 24) as vector outlines, plain and filled. The outlines come from
// github.com/google/material-design-icons under the Apache License 2.0;
// gen.go fetches them.
package icons

import (
	"sync"

	"github.com/mago-ui/mago/paint"
)

//go:generate go run gen.go

// Icon is a Material Symbol.
type Icon struct {
	Name           string
	outline, solid string // SVG path data in the 0..960 grid, y from -960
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
func (i Icon) IsZero() bool { return i.Name == "" }

type key struct {
	name   string
	filled bool
}

var cache sync.Map
