package ui

import (
	"image"
	"testing"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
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

// The release keys give the capture back until the element is clicked
// again: Ctrl and Alt let go reach the element; a release key does not.
func TestCaptureRelease(t *testing.T) {
	fb := NewFramebuffer(40, 20)
	var got []KeyEvent
	release := CaptureRelease{}
	h := newHarness(t, fn(func() Node {
		return Box{Width: 80, Height: 40, Child: Surface{Buffer: fb, Capture: InputCapture{Keys: true, Release: release},
			OnKey: func(e KeyEvent) { got = append(got, e) }}}
	}), 300, 200)
	h.click(40, 20)
	send := func(k key.Code, pressed bool, mods key.Modifiers) {
		h.w.Event(KeyEvent{Key: k, Pressed: pressed, Mods: mods})
		h.frame()
	}
	captured := func() bool { c, _ := h.w.InputCapture(); return c.Keys }

	// Ctrl+Alt+T goes through and keeps the capture.
	send(key.ControlLeft, true, 0)
	send(key.AltLeft, true, key.ModCtrl)
	send(key.T, true, key.ModCtrl|key.ModAlt)
	send(key.T, false, key.ModCtrl|key.ModAlt)
	send(key.AltLeft, false, key.ModCtrl|key.ModAlt)
	send(key.ControlLeft, false, key.ModCtrl)
	if !captured() || len(got) != 6 {
		t.Fatalf("Ctrl+Alt+T: captured %v, %d keys", captured(), len(got))
	}
	// Ctrl+Alt alone releases; the element still sees every key.
	send(key.ControlLeft, true, 0)
	send(key.AltLeft, true, key.ModCtrl)
	send(key.AltLeft, false, key.ModCtrl|key.ModAlt)
	if captured() || !h.w.CaptureReleased() {
		t.Fatal("Ctrl+Alt did not release")
	}
	send(key.ControlLeft, false, key.ModCtrl)
	if len(got) != 10 {
		t.Errorf("%d keys, want 10", len(got))
	}
	h.click(40, 20)
	if !captured() {
		t.Fatal("a click did not take the capture again")
	}

	// A release key is not the element's.
	release = CaptureRelease{Key: key.ControlRight}
	h.click(40, 20) // builds again
	got = nil
	send(key.ControlRight, true, 0)
	send(key.ControlRight, false, key.ModCtrl)
	if captured() || len(got) != 0 {
		t.Errorf("right Ctrl: captured %v, keys %v", captured(), got)
	}
	send(key.A, true, 0)
	if len(got) != 1 {
		t.Errorf("keys after the release: %v", got)
	}

	b := Behavior{OS: "linux"}
	for _, c := range []struct {
		r    CaptureRelease
		os   string
		want string
	}{
		{CaptureRelease{}, "linux", "Ctrl+Alt"},
		{CaptureRelease{}, "darwin", "⌃⌥"},
		{CaptureRelease{Key: key.ControlRight}, "windows", "Right Ctrl"},
		{CaptureRelease{Key: key.F12, Mods: key.ModShift}, "linux", "Shift+F12"},
	} {
		b.OS = c.os
		if s := c.r.Label(b); s != c.want {
			t.Errorf("%+v on %s: %q, want %q", c.r, c.os, s, c.want)
		}
	}
}
