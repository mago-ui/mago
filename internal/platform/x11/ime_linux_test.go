package x11

import (
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/imdbus"
	"github.com/mago-ui/mago/internal/platform/imdbus/imdbustest"
)

// TestInputMethod types into a window's text field through a private
// IBus with anthy, the way the driver passes X key events: the input
// method takes the letters (no key events reach the application), the
// field shows the preedit, Space converts and Return commits. A key it
// does not take goes to the application.
func TestInputMethod(t *testing.T) {
	addr := imdbustest.StartIBus(t)
	im, err := imdbus.OpenIBus(addr, "mago-x11-test")
	if err != nil {
		t.Fatal(err)
	}
	defer im.Close()
	if err := imdbus.SetIBusEngine(im, "anthy"); err != nil {
		t.Skipf("anthy: %v", err)
	}
	// X keycodes (evdev + 8) of a US layout.
	codes := map[rune]byte{'n': 57, 'i': 31, 'h': 43, 'o': 32, 'g': 42, ' ': 65, '\r': 36}
	d := New()
	d.km = &keymap{first: 8, per: 2, syms: make([]uint32, 2*250)}
	for r, c := range codes {
		sym := uint32(r)
		if r == '\r' {
			sym = 0xff0d
		}
		d.km.syms[int(c-8)*2] = sym
	}
	d.km.setModifiers(nil, 0)
	w := &Window{d: d, text: &platform.TextInputState{}}
	d.focus, d.im, d.imEvents = w, im, im.Events()
	d.imWin = w
	if err := im.FocusIn(); err != nil {
		t.Fatal(err)
	}
	settle := func() {
		for {
			select {
			case e := <-d.imEvents:
				d.imEvent(e)
			case <-time.After(150 * time.Millisecond):
				return
			}
		}
	}
	settle()
	d.q.Drain()
	typeKey := func(r rune) {
		w.key(codes[r], 0, true)
		w.key(codes[r], 0, false)
		settle()
	}
	for _, r := range "nihongo" {
		typeKey(r)
	}
	var preedit string
	for _, e := range d.q.Drain() {
		switch e := e.(type) {
		case platform.KeyEvent:
			t.Errorf("a key the input method took reached the application: %v", e.Key)
		case platform.PreeditEvent:
			preedit = e.Text
		}
	}
	if preedit != "にほんご" {
		t.Fatalf("preedit %q", preedit)
	}
	typeKey(' ')
	typeKey('\r')
	var text string
	for _, e := range d.q.Drain() {
		if e, ok := e.(platform.TextEvent); ok {
			text += e.Text
		}
	}
	if text != "日本語" {
		t.Errorf("committed %q", text)
	}
	// With nothing composed, Return is the application's.
	typeKey('\r')
	var enter bool
	for _, e := range d.q.Drain() {
		if k, ok := e.(platform.KeyEvent); ok && k.Key == platform.KeyEnter && k.Pressed {
			enter = true
		}
	}
	if !enter {
		t.Error("Return did not reach the application")
	}
}
