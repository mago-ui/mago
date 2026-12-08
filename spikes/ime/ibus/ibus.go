// Package ibus is a pure-Go IBus client over D-Bus (spike 1.5).
//
// An app creates an input context, feeds it key events and receives
// preedit text, candidate lists and committed text as events. With the
// LookupTable capability the candidates come to the app, which draws them
// next to its own cursor; without it the IBus panel draws them at the
// position given by SetCursorLocation.
package ibus

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	busName            = "org.freedesktop.IBus"
	busPath            = "/org/freedesktop/IBus"
	icIface            = "org.freedesktop.IBus.InputContext"
	ReleaseMask uint32 = 1 << 30 // IBUS_RELEASE_MASK in the key state
)

// Capabilities of the client (IBusCapabilite).
const (
	CapPreeditText     uint32 = 1 << 0
	CapAuxiliaryText   uint32 = 1 << 1
	CapLookupTable     uint32 = 1 << 2
	CapFocus           uint32 = 1 << 3
	CapProperty        uint32 = 1 << 4
	CapSurroundingText uint32 = 1 << 5
)

// EventKind tells what an Event carries.
type EventKind int

const (
	Commit     EventKind = iota // Text was committed
	Preedit                     // Text is the composition in progress, Cursor is a rune offset
	Candidates                  // Candidates and Selected describe the current page
	ForwardKey                  // the engine passes a key back to the app
)

// Event is one notification from the input method.
type Event struct {
	Kind       EventKind
	Text       string
	Cursor     int
	Visible    bool
	Candidates []string
	Labels     []string
	Selected   int // index within Candidates, -1 if none
	Keyval     uint32
	Keycode    uint32
	State      uint32
}

// Address finds the IBus bus: $IBUS_ADDRESS, or the address file the
// running daemon wrote for this display.
func Address() (string, error) {
	if a := os.Getenv("IBUS_ADDRESS"); a != "" {
		return a, nil
	}
	id, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		if id, err = os.ReadFile("/var/lib/dbus/machine-id"); err != nil {
			return "", err
		}
	}
	display := os.Getenv("WAYLAND_DISPLAY")
	if display == "" {
		display = os.Getenv("DISPLAY")
		// ":0.0" → "0"
		display = strings.TrimPrefix(display, ":")
		if i := strings.IndexByte(display, '.'); i >= 0 {
			display = display[:i]
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-unix-%s", strings.TrimSpace(string(id)), display)
	f, err := os.Open(filepath.Join(cfg, "ibus", "bus", name))
	if err != nil {
		return "", fmt.Errorf("ibus is not running for this display: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "IBUS_ADDRESS="); ok {
			return v, nil
		}
	}
	return "", errors.New("no IBUS_ADDRESS in " + f.Name())
}

// Client is a connection to the IBus daemon.
type Client struct {
	conn     *dbus.Conn
	signals  chan *dbus.Signal
	contexts map[dbus.ObjectPath]chan Event
	add      chan ctxReg
}

type ctxReg struct {
	path dbus.ObjectPath
	ch   chan Event
}

// Dial connects to the IBus bus at addr.
func Dial(addr string) (*Client, error) {
	conn, err := dbus.Dial(addr)
	if err != nil {
		return nil, err
	}
	if err := conn.Auth(nil); err != nil {
		conn.Close()
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		conn.Close()
		return nil, err
	}
	c := &Client{conn: conn, signals: make(chan *dbus.Signal, 64), contexts: map[dbus.ObjectPath]chan Event{}, add: make(chan ctxReg)}
	conn.Signal(c.signals)
	conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, "type='signal',interface='"+icIface+"'")
	go c.route()
	return c, nil
}

// Close disconnects.
func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) route() {
	for {
		select {
		case r := <-c.add:
			c.contexts[r.path] = r.ch
		case s, ok := <-c.signals:
			if !ok {
				for _, ch := range c.contexts {
					close(ch)
				}
				return
			}
			ch := c.contexts[s.Path]
			if ch == nil {
				continue
			}
			if ev, ok := decode(s); ok {
				ch <- ev
			}
		}
	}
}

// Context is an input context: one per text field (or per window).
type Context struct {
	obj    dbus.BusObject
	bus    dbus.BusObject
	Events <-chan Event
}

// NewContext creates an input context with the given capabilities.
func (c *Client) NewContext(name string, caps uint32) (*Context, error) {
	var path dbus.ObjectPath
	if err := c.conn.Object(busName, busPath).Call(busName+".CreateInputContext", 0, name).Store(&path); err != nil {
		return nil, fmt.Errorf("CreateInputContext: %w", err)
	}
	ch := make(chan Event, 64)
	c.add <- ctxReg{path, ch}
	ctx := &Context{obj: c.conn.Object(busName, path), bus: c.conn.Object(busName, busPath), Events: ch}
	return ctx, ctx.call("SetCapabilities", caps)
}

func (x *Context) call(method string, args ...any) error {
	return x.obj.Call(icIface+"."+method, 0, args...).Err
}

// FocusIn tells the engine the field has focus.
func (x *Context) FocusIn() error { return x.call("FocusIn") }

// FocusOut tells the engine the field lost focus.
func (x *Context) FocusOut() error { return x.call("FocusOut") }

// Reset drops the composition in progress.
func (x *Context) Reset() error { return x.call("Reset") }

// SetEngine switches the input method, e.g. "anthy", "libpinyin",
// "xkb:us::eng". IBus defaults to one engine for all apps
// (use-global-engine); then the per-context call is refused and the global
// engine is switched instead, as the IBus panel does.
func (x *Context) SetEngine(name string) error {
	err := x.call("SetEngine", name)
	if err != nil && strings.Contains(err.Error(), "global-engine") {
		err = x.bus.Call(busName+".SetGlobalEngine", 0, name).Err
	}
	return err
}

// SetCursorLocation places the panel's candidate window (screen coordinates).
func (x *Context) SetCursorLocation(px, py, w, h int32) error {
	return x.call("SetCursorLocation", px, py, w, h)
}

// ProcessKeyEvent offers a key to the engine. keyval is an X keysym, keycode
// the evdev code, state the modifier mask (| ReleaseMask on release). It
// reports whether the engine consumed the key; if not, the app handles it.
func (x *Context) ProcessKeyEvent(keyval, keycode, state uint32) (bool, error) {
	var handled bool
	err := x.obj.Call(icIface+".ProcessKeyEvent", 0, keyval, keycode, state).Store(&handled)
	return handled, err
}

// text extracts the string from a serialized IBusText: (sa{sv}sv).
func text(v dbus.Variant) string {
	if s, ok := v.Value().([]any); ok && len(s) >= 3 {
		if t, ok := s[2].(string); ok {
			return t
		}
	}
	return ""
}

func decode(s *dbus.Signal) (Event, bool) {
	name := strings.TrimPrefix(s.Name, icIface+".")
	b := s.Body
	switch name {
	case "CommitText":
		if len(b) >= 1 {
			if v, ok := b[0].(dbus.Variant); ok {
				return Event{Kind: Commit, Text: text(v)}, true
			}
		}
	case "UpdatePreeditText":
		if len(b) >= 3 {
			v, _ := b[0].(dbus.Variant)
			cur, _ := b[1].(uint32)
			vis, _ := b[2].(bool)
			return Event{Kind: Preedit, Text: text(v), Cursor: int(cur), Visible: vis}, true
		}
	case "HidePreeditText":
		return Event{Kind: Preedit}, true
	case "UpdateLookupTable":
		if len(b) >= 2 {
			v, _ := b[0].(dbus.Variant)
			vis, _ := b[1].(bool)
			return lookupTable(v, vis), true
		}
	case "HideLookupTable":
		return Event{Kind: Candidates, Selected: -1}, true
	case "ForwardKeyEvent":
		if len(b) >= 3 {
			kv, _ := b[0].(uint32)
			kc, _ := b[1].(uint32)
			st, _ := b[2].(uint32)
			return Event{Kind: ForwardKey, Keyval: kv, Keycode: kc, State: st}, true
		}
	}
	return Event{}, false
}

// lookupTable decodes IBusLookupTable: (sa{sv}uubbiavav) and keeps the
// current page only.
func lookupTable(v dbus.Variant, visible bool) Event {
	ev := Event{Kind: Candidates, Selected: -1, Visible: visible}
	s, ok := v.Value().([]any)
	if !ok || len(s) < 9 {
		return ev
	}
	pageSize, _ := s[2].(uint32)
	cursor, _ := s[3].(uint32)
	cursorVisible, _ := s[4].(bool)
	cands, _ := s[7].([]dbus.Variant)
	labels, _ := s[8].([]dbus.Variant)
	if pageSize == 0 {
		pageSize = uint32(max(len(cands), 1))
	}
	start := int(cursor/pageSize) * int(pageSize)
	end := min(start+int(pageSize), len(cands))
	for i := start; i < end; i++ {
		ev.Candidates = append(ev.Candidates, text(cands[i]))
		if i-start < len(labels) {
			ev.Labels = append(ev.Labels, text(labels[i-start]))
		}
	}
	if cursorVisible && len(ev.Candidates) > 0 {
		ev.Selected = int(cursor) - start
	}
	return ev
}
