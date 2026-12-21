package x11

import (
	"os"

	"github.com/jezek/xgb/xproto"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/imdbus"
)

// The input method (ADR 0006): Fcitx 5 or IBus over D-Bus. One input
// context serves the driver; it has the focus while a window with the
// keyboard focus has a text field that is not a password. Keys go to it
// first, and what it takes does not reach the application.

// openIM connects to the session's input method, if any.
func (d *Driver) openIM() {
	c, err := imdbus.Open(d.appID, "x11:"+os.Getenv("DISPLAY"))
	if err != nil {
		return
	}
	d.im, d.imEvents = c, c.Events()
}

func (d *Driver) closeIM() {
	if d.im != nil {
		_ = d.im.Close()
		d.im, d.imEvents, d.imWin = nil, nil, nil
	}
}

// applyIM gives the input context the focus of w's text field, or takes
// it away, and places its candidate window. Loop goroutine.
func (w *Window) applyIM() {
	d := w.d
	if d.im == nil {
		return
	}
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	active := d.focus == w && t != nil && t.Kind != platform.InputPassword
	switch {
	case active && d.imWin != w:
		if d.imWin != nil {
			d.imWin.imOff()
		}
		d.imWin = w
		_ = d.im.FocusIn()
	case !active && d.imWin == w:
		w.imOff()
		d.imWin = nil
	}
	if active {
		w.placeIM()
	}
}

// imOff takes the focus from the input context and drops the
// composition the field shows.
func (w *Window) imOff() {
	d := w.d
	_ = d.im.Reset()
	_ = d.im.FocusOut()
	clear(w.imTook)
	if w.preedit {
		w.preedit = false
		d.q.Push(platform.PreeditEvent{Window: w})
	}
}

// placeIM tells the input method where the caret is on the screen.
func (w *Window) placeIM() {
	d := w.d
	w.mu.Lock()
	t := w.text
	w.mu.Unlock()
	if t == nil || d.im == nil || d.imWin != w || d.c == nil {
		return
	}
	c := t.Caret
	r, err := xproto.TranslateCoordinates(d.c, w.id, d.screen.Root, int16(c.Min.X), int16(c.Min.Y)).Reply()
	if err != nil {
		return
	}
	_ = d.im.SetCursor(int32(r.DstX), int32(r.DstY), int32(max(c.Dx(), 1)), int32(max(c.Dy(), 1)))
}

// imKey offers a key to the input method and reports whether it took
// it. The release of a key it took is its own too.
func (w *Window) imKey(code byte, state uint16, pressed bool, k platform.Key) bool {
	d := w.d
	if d.im == nil || d.imWin != w {
		return false
	}
	sym := d.km.keysym(code, state)
	took, err := d.im.ProcessKey(sym, uint32(code), uint32(state&0xff), !pressed, uint32(d.time)) // modifiers, not the group
	if err != nil {
		return false
	}
	if w.imTook == nil {
		w.imTook = map[platform.Key]bool{}
	}
	if pressed {
		if took {
			w.imTook[k] = true
		}
		return took
	}
	if w.imTook[k] {
		delete(w.imTook, k)
		return true
	}
	return false
}

// imEvent handles what the input method sends.
func (d *Driver) imEvent(e imdbus.Event) {
	w := d.imWin
	if w == nil {
		return
	}
	switch e.Kind {
	case imdbus.Commit:
		if w.preedit {
			w.preedit = false // the commit replaces it
		}
		if e.Text != "" {
			d.q.Push(platform.TextEvent{Window: w, Text: e.Text})
		}
	case imdbus.Preedit:
		if e.Text == "" && !w.preedit {
			return
		}
		w.preedit = e.Text != ""
		d.q.Push(platform.PreeditEvent{Window: w, Text: e.Text, CaretStart: e.Cursor, CaretEnd: e.Cursor})
	case imdbus.Forward: // a key the input method passes on: the application's
		code := byte(e.Keycode)
		if code == 0 {
			code = d.km.codeOf(e.Keysym)
		}
		if code != 0 {
			w.keyToApp(code, uint16(e.State), !e.Release)
		}
	}
}

// codeOf returns a keycode that gives keysym s without modifiers or with
// Shift, or 0.
func (k *keymap) codeOf(s uint32) byte {
	if k == nil || k.per == 0 {
		return 0
	}
	for i, x := range k.syms {
		if x == s && i%k.per < 2 {
			return k.first + byte(i/k.per)
		}
	}
	return 0
}
