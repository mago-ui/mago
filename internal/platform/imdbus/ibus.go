package imdbus

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	ibusName = "org.freedesktop.IBus"
	ibusPath = "/org/freedesktop/IBus"
	ibusIC   = "org.freedesktop.IBus.InputContext"

	ibusRelease = 1 << 30 // IBUS_RELEASE_MASK in the key state
)

// IBus capabilities (IBusCapabilite).
const (
	ibusCapPreedit = 1 << 0
	ibusCapFocus   = 1 << 3
)

// IBusAddress finds the IBus bus: $IBUS_ADDRESS, or the address file the
// running daemon wrote for this display.
func IBusAddress() (string, error) {
	if a := os.Getenv("IBUS_ADDRESS"); a != "" {
		return a, nil
	}
	id, err := os.ReadFile("/etc/machine-id")
	if err != nil {
		if id, err = os.ReadFile("/var/lib/dbus/machine-id"); err != nil {
			return "", err
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	f, err := os.Open(filepath.Join(cfg, "ibus", "bus", ibusFile(strings.TrimSpace(string(id)), os.Getenv("WAYLAND_DISPLAY"), os.Getenv("DISPLAY"))))
	if err != nil {
		return "", fmt.Errorf("imdbus: ibus does not run for this display: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "IBUS_ADDRESS="); ok {
			return v, nil
		}
	}
	return "", errors.New("imdbus: no IBUS_ADDRESS in " + f.Name())
}

// ibusFile names the address file: the machine id, then "unix", the
// host and the display ("0" of ":0.0"; the Wayland socket on Wayland).
func ibusFile(machineID, wayland, display string) string {
	if wayland != "" {
		return machineID + "-unix-" + wayland
	}
	host, rest, _ := strings.Cut(display, ":")
	num, _, _ := strings.Cut(rest, ".")
	if host == "" {
		host = "unix"
	}
	return machineID + "-" + host + "-" + num
}

// ibus is an input context of IBus.
type ibus struct {
	conn   *dbus.Conn
	ic     dbus.BusObject
	events chan Event
	once   sync.Once
}

// OpenIBus creates an input context on the IBus bus at addr.
func OpenIBus(addr, program string) (Context, error) {
	conn, err := dbus.Dial(addr)
	if err != nil {
		return nil, err
	}
	if err := conn.Auth(nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var path dbus.ObjectPath
	if err := conn.Object(ibusName, ibusPath).Call(ibusName+".CreateInputContext", 0, program).Store(&path); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("imdbus: CreateInputContext: %w", err)
	}
	b := &ibus{conn: conn, ic: conn.Object(ibusName, path), events: make(chan Event, 64)}
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(ibusIC)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	go b.route(signals, path)
	if err := b.call("SetCapabilities", uint32(ibusCapPreedit|ibusCapFocus)); err != nil {
		_ = b.Close()
		return nil, err
	}
	return b, nil
}

func (b *ibus) route(signals chan *dbus.Signal, path dbus.ObjectPath) {
	defer close(b.events)
	for s := range signals {
		if s.Path != path {
			continue
		}
		if e, ok := decodeIBus(strings.TrimPrefix(s.Name, ibusIC+"."), s.Body); ok {
			b.events <- e
		}
	}
}

// ibusText reads a serialized IBusText, (sa{sv}sv): its string.
func ibusText(v any) string {
	if vv, ok := v.(dbus.Variant); ok {
		v = vv.Value()
	}
	if s, ok := v.([]any); ok && len(s) >= 3 {
		if t, ok := s[2].(string); ok {
			return t
		}
	}
	return ""
}

// decodeIBus turns a signal of the input context into an Event.
func decodeIBus(name string, b []any) (Event, bool) {
	switch name {
	case "CommitText":
		if len(b) >= 1 {
			return Event{Kind: Commit, Text: ibusText(b[0])}, true
		}
	case "UpdatePreeditText", "UpdatePreeditTextWithMode": // text, cursor in characters, visible
		if len(b) >= 3 {
			s := ibusText(b[0])
			cur, _ := b[1].(uint32)
			if vis, _ := b[2].(bool); !vis {
				s = ""
			}
			return Event{Kind: Preedit, Text: s, Cursor: runeOffset(s, int(cur))}, true
		}
	case "HidePreeditText":
		return Event{Kind: Preedit}, true
	case "ForwardKeyEvent": // keyval, keycode (evdev), state
		if len(b) >= 3 {
			sym, _ := b[0].(uint32)
			code, _ := b[1].(uint32)
			st, _ := b[2].(uint32)
			return Event{Kind: Forward, Keysym: sym, Keycode: code + 8, State: st &^ ibusRelease, Release: st&ibusRelease != 0}, true
		}
	}
	return Event{}, false
}

func (b *ibus) call(method string, args ...any) error {
	return b.ic.Call(ibusIC+"."+method, 0, args...).Err
}

func (b *ibus) Name() string                     { return "ibus" }
func (b *ibus) FocusIn() error                   { return b.call("FocusIn") }
func (b *ibus) FocusOut() error                  { return b.call("FocusOut") }
func (b *ibus) Reset() error                     { return b.call("Reset") }
func (b *ibus) Events() <-chan Event             { return b.events }
func (b *ibus) SetCursor(x, y, w, h int32) error { return b.call("SetCursorLocation", x, y, w, h) }

// ProcessKey implements Context. IBus takes evdev keycodes.
func (b *ibus) ProcessKey(keysym, keycode, state uint32, release bool, _ uint32) (bool, error) {
	if release {
		state |= ibusRelease
	}
	if keycode >= 8 {
		keycode -= 8
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyTimeout)
	defer cancel()
	var took bool
	err := b.ic.CallWithContext(ctx, ibusIC+".ProcessKeyEvent", 0, keysym, keycode, state).Store(&took)
	return took, err
}

// SetIBusEngine switches the engine of an IBus context, for tests and
// tools: IBus usually keeps one engine for all applications, and then the
// global one changes. Applications leave the engine to the user.
func SetIBusEngine(c Context, name string) error {
	b, ok := c.(*ibus)
	if !ok {
		return errors.New("imdbus: not an IBus context")
	}
	return b.setEngine(name)
}

func (b *ibus) setEngine(name string) error {
	err := b.call("SetEngine", name)
	if err != nil && strings.Contains(err.Error(), "global-engine") {
		err = b.conn.Object(ibusName, ibusPath).Call(ibusName+".SetGlobalEngine", 0, name).Err
	}
	return err
}

func (b *ibus) Close() error {
	var err error
	b.once.Do(func() {
		_ = b.call("Destroy")
		err = b.conn.Close()
	})
	return err
}
