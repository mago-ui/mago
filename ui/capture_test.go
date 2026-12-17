package ui

import (
	"image"
	"testing"

	"github.com/mago-ui/mago/paint"
)

// The capture follows the keyboard focus; the cursor image follows the
// pointer.
func TestInputCaptureFollowsFocus(t *testing.T) {
	fb := NewFramebuffer(40, 20)
	img := &CursorImage{Image: image.NewRGBA(image.Rect(0, 0, 8, 8))}
	var moved []RelativeMotionEvent
	h := newHarness(t, fn(func() Node {
		return Column(
			Box{Width: 80, Height: 40, Child: Surface{Buffer: fb, Capture: InputCapture{Keys: true, Pointer: PointerConfine},
				Cursor: img, OnRelative: func(e RelativeMotionEvent) { moved = append(moved, e) }}},
			button("Кнопка", func() {}))
	}), 300, 200)
	if c, _ := h.w.InputCapture(); c != (InputCapture{}) {
		t.Errorf("before focus: %+v", c)
	}
	h.click(40, 20)
	c, r := h.w.InputCapture()
	if !c.Keys || c.Pointer != PointerConfine || r != (paint.Rect{X1: 80, Y1: 40}) {
		t.Errorf("focused: %+v in %v", c, r)
	}
	if h.w.CursorImage() != img {
		t.Error("no cursor image over the surface")
	}
	h.w.Event(RelativeMotionEvent{Delta: paint.Pt(4, 2), Raw: paint.Pt(4, 2)})
	if len(moved) != 1 || moved[0].Delta != paint.Pt(2, 1) { // 40×20 shown at 80×40
		t.Errorf("motion %+v", moved)
	}
	bx, by := center(h.find(func(n Node) bool { _, ok := n.(Clickable); return ok })[0])
	h.click(bx, by)
	if c, _ := h.w.InputCapture(); c != (InputCapture{}) {
		t.Errorf("focus moved on: %+v", c)
	}
	if h.w.CursorImage() != nil {
		t.Error("cursor image away from the surface")
	}
}
