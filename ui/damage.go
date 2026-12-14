package ui

import (
	"image"
	"slices"

	"github.com/mago-ui/mago/paint"
)

// sameOps reports whether two runs of operations draw the same thing.
func sameOps(la *paint.List, a []int32, lb *paint.List, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameOp(la.Op(int(a[i])), lb.Op(int(b[i]))) {
			return false
		}
	}
	return true
}

func sameOp(a, b *paint.Op) bool {
	if a.Kind != b.Kind || a.Transform != b.Transform {
		return false
	}
	switch a.Kind {
	case paint.OpPop:
		return true
	case paint.OpClipRRect, paint.OpClipPath, paint.OpLayer:
		// Their bounds follow the content, which is compared with the
		// operations inside.
	default:
		if a.Bounds != b.Bounds {
			return false
		}
	}
	return a.RRect == b.RRect && a.Rule == b.Rule && a.Blur == b.Blur && a.Opacity == b.Opacity &&
		a.Font == b.Font && a.Size == b.Size &&
		slices.Equal(a.Glyphs, b.Glyphs) &&
		slices.Equal(a.Path.Verbs, b.Path.Verbs) && slices.Equal(a.Path.Points, b.Path.Points) &&
		sameBrush(&a.Brush, &b.Brush) && sameStroke(&a.Stroke, &b.Stroke)
}

func sameBrush(a, b *paint.Brush) bool {
	if a.Color != b.Color || a.Image != b.Image || a.ImageRect != b.ImageRect || a.Filter != b.Filter {
		return false
	}
	ga, gb := a.Gradient, b.Gradient
	if ga == gb {
		return true
	}
	if ga == nil || gb == nil {
		return false
	}
	return ga.Kind == gb.Kind && ga.P0 == gb.P0 && ga.P1 == gb.P1 && ga.Radius == gb.Radius &&
		ga.Extend == gb.Extend && slices.Equal(ga.Stops, gb.Stops)
}

func sameStroke(a, b *paint.Stroke) bool {
	return a.Width == b.Width && a.Cap == b.Cap && a.Join == b.Join && a.MiterLimit == b.MiterLimit &&
		a.DashOffset == b.DashOffset && slices.Equal(a.Dash, b.Dash)
}

// damageSet collects changed device rectangles.
type damageSet struct{ rects []image.Rectangle }

func (d *damageSet) addOps(l *paint.List, ops []int32) {
	for _, i := range ops {
		if r := l.Op(int(i)).Bounds; !r.Empty() {
			d.rects = append(d.rects, r)
		}
	}
}

// maxDamage is the most rectangles reported; more are merged into their
// bounding box.
const maxDamage = 16

// result clips the rectangles to the window, merges overlapping ones and
// returns at most maxDamage.
func (d *damageSet) result(window image.Rectangle) []image.Rectangle {
	var out []image.Rectangle
	for _, r := range d.rects {
		r = r.Intersect(window)
		if r.Empty() {
			continue
		}
		// Merge with any rectangle it touches until none does.
		for merged := true; merged; {
			merged = false
			for i, o := range out {
				if !o.Intersect(r.Inset(-1)).Empty() {
					r = r.Union(o)
					out = slices.Delete(out, i, i+1)
					merged = true
					break
				}
			}
		}
		out = append(out, r)
	}
	if len(out) > maxDamage {
		u := out[0]
		for _, r := range out[1:] {
			u = u.Union(r)
		}
		out = []image.Rectangle{u}
	}
	return out
}
