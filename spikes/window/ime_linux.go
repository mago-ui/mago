package main

// Spike 1.5 scene: a text field fed by an input method through IBus, or
// on Wayland through the compositor's text-input-v3 (textinput_linux.go).
//
//	go run ./window -scene ime          # text-input-v3 on Wayland if offered, else IBus
//	go run ./window -scene ime -im ibus # F1 English, F2 Japanese (anthy), F3 Chinese (libpinyin)
//
// Keys go to IBus first; what it does not consume is handled by the field.
// The context has the LookupTable capability, so the candidates come to the
// app and are drawn next to the caret, in the app's own style.

import (
	"time"
	"unicode/utf8"

	"github.com/mago-ui/mago/spikes/ime/ibus"
	"github.com/mago-ui/mago/spikes/xkb"
)

func init() {
	extraScenes["ime"] = func(o options) (renderer, error) { return newIMERenderer(o) }
}

// keyHandler is implemented by renderers that take keyboard input.
type keyHandler interface {
	// Key gets the evdev code, the keysym from the keymap (0 if there is
	// none) and the effective real modifiers.
	Key(evdev, sym uint32, pressed bool, mods uint32)
	Focus(in bool)
}

var engines = []struct{ name, label string }{
	{"xkb:us::eng", "English"},
	{"anthy", "日本語 (anthy)"},
	{"libpinyin", "中文 (libpinyin)"},
}

// imeRenderer is the ime scene on Linux: the shared field fed by IBus.
type imeRenderer struct {
	*imeField
	engine int // index in engines; guarded by imeField.mu
	mods   uint32
	ctx    *ibus.Context
	daemon *ibus.Daemon
	// compose handles dead keys and the Compose key for keys no input
	// method took (text-input-v3 path); IBus does its own. Guarded by mu.
	compose *xkb.ComposeState
}

func newIMERenderer(o options) (*imeRenderer, error) {
	f, err := newIMEField("подключаюсь к IBus…", []string{"Noto Sans", "Noto Sans CJK JP", "Noto Sans CJK SC", "sans-serif"})
	if err != nil {
		return nil, err
	}
	r := &imeRenderer{imeField: f}
	if o.textInput {
		// The compositor's input method is used (text-input_linux.go):
		// keys it does not consume arrive as ordinary keyboard events.
		f.status = "text-input-v3: жду фокус окна…"
		eventf("ime: using Wayland text-input-v3")
		r.loadCompose(xkb.ComposeEnv{})
		return r, nil
	}
	if o.im == "none" {
		f.status = "без метода ввода: мёртвые клавиши и Compose обрабатывает приложение"
		eventf("ime: no input method")
		r.loadCompose(xkb.ComposeEnv{})
		return r, nil
	}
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

// loadCompose reads the user's or the locale's Compose table.
func (r *imeRenderer) loadCompose(env xkb.ComposeEnv) {
	t0 := time.Now()
	t, path, err := xkb.LoadCompose(env)
	if err != nil {
		eventf("compose: %v; dead keys and the Compose key are off", err)
		return
	}
	r.compose = t.NewState()
	eventf("compose: %s, %d sequences, loaded in %v", path, t.Len(), time.Since(t0).Round(time.Microsecond))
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
	if r.compose != nil && r.compose.Status() == xkb.ComposeComposing {
		r.compose.Reset()
		r.preedit, r.preCursor = "", 0
	}
	r.mu.Unlock()
	if ctx != nil {
		if in {
			ctx.FocusIn()
		} else {
			ctx.FocusOut()
		}
	}
}

// Key gets evdev key codes and keysyms from the window. Without a keymap
// (sym 0) the code is mapped with a fixed US table.
// Real modifier bits as wl_keyboard.modifiers sends them: Control, Mod1
// (Alt) and Mod4 (Super). XKB keeps the eight real modifiers first.
const shortcutMods = 1<<2 | 1<<3 | 1<<6

func (r *imeRenderer) Key(code, sym uint32, pressed bool, mods uint32) {
	r.mu.Lock()
	r.mods = mods
	ctx := r.ctx
	r.mu.Unlock()
	if pressed && code >= 59 && code <= 61 { // F1..F3
		go r.switchEngine(int(code - 59))
		return
	}
	if sym == 0 {
		sym = keysym(code, mods&1 != 0)
	}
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
		if ctx == nil {
			// text-input-v3: the input method passed this key on.
			eventf("ime: key %d (keysym %#x %q) not consumed by the input method", code, sym, xkb.Rune(sym))
		}
		r.mu.Lock()
		// Ctrl, Alt and Super make a shortcut, not text (Mod2 is Num Lock
		// and Mod5 is AltGr, which type characters).
		if mods&shortcutMods == 0 || xkb.IsModifier(sym) {
			if !r.composeKey(sym) {
				r.applyKey(sym)
			}
		}
		r.dirty = true
		r.mu.Unlock()
	}
}

// composeKey feeds a pressed keysym to the Compose state and reports
// whether it took the key. While a sequence is typed, it is shown as an
// underlined preedit ("´", "·o"), like GTK and Qt do. Caller holds mu.
func (r *imeRenderer) composeKey(sym uint32) bool {
	c := r.compose
	if c == nil || !c.Feed(sym) {
		return false
	}
	switch c.Status() {
	case xkb.ComposeComposing:
		var pre []rune
		for _, s := range c.Sequence() {
			if d := xkb.DeadRune(s); d != 0 {
				pre = append(pre, d)
			}
		}
		r.preedit, r.preCursor = string(pre), len(pre)
		return true
	case xkb.ComposeComposed:
		str, _ := c.Result()
		r.text += str
		r.preedit, r.preCursor = "", 0
		eventf("compose: %q", str)
		return true
	case xkb.ComposeCancelled:
		r.preedit, r.preCursor = "", 0
		eventf("compose: sequence cancelled")
		return true
	}
	return false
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
	case sym == 0xff0d || sym == 0xff09 || sym == 0xff8d: // Return, Tab, KP_Enter: single-line field
	default:
		if c := xkb.Rune(sym); c >= 0x20 && c != 0x7f {
			r.text += string(c)
		}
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

func (r *imeRenderer) Close() {
	r.mu.Lock()
	eventf("ime: field text on close: %q", r.text)
	d := r.daemon
	r.mu.Unlock()
	if d != nil {
		d.Stop()
	}
}
