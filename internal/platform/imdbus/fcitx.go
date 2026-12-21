package imdbus

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	fcitxName  = "org.fcitx.Fcitx5"
	fcitxPath  = "/org/freedesktop/portal/inputmethod"
	fcitxIM    = "org.fcitx.Fcitx.InputMethod1"
	fcitxIC    = "org.fcitx.Fcitx.InputContext1"
	keyTimeout = time.Second // an engine that does not answer lets the key go to the application
)

// Fcitx 5 capability flags (fcitx::CapabilityFlag).
const (
	fcitxCapPreedit             = 1 << 1
	fcitxCapFormattedPreedit    = 1 << 4
	fcitxCapClientUnfocusCommit = 1 << 5
)

// fcitx is an input context of Fcitx 5.
type fcitx struct {
	conn   *dbus.Conn
	ic     dbus.BusObject
	events chan Event
	once   sync.Once
}

func openFcitx(program, display string) (Context, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	var path dbus.ObjectPath
	var uuid []byte
	args := []struct{ K, V string }{{"program", program}, {"display", display}}
	if err := conn.Object(fcitxName, fcitxPath).Call(fcitxIM+".CreateInputContext", 0, args).Store(&path, &uuid); err != nil {
		_ = conn.Close()
		return nil, err
	}
	f := &fcitx{conn: conn, ic: conn.Object(fcitxName, path), events: make(chan Event, 64)}
	if err := conn.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(fcitxIC)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	signals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	go f.route(signals, path)
	if err := f.call("SetCapability", uint64(fcitxCapPreedit|fcitxCapFormattedPreedit|fcitxCapClientUnfocusCommit)); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func (f *fcitx) route(signals chan *dbus.Signal, path dbus.ObjectPath) {
	defer close(f.events)
	for s := range signals {
		if s.Path != path {
			continue
		}
		if e, ok := decodeFcitx(strings.TrimPrefix(s.Name, fcitxIC+"."), s.Body); ok {
			f.events <- e
		}
	}
}

// decodeFcitx turns a signal of the input context into an Event.
func decodeFcitx(name string, b []any) (Event, bool) {
	switch name {
	case "CommitString":
		if len(b) == 1 {
			s, _ := b[0].(string)
			return Event{Kind: Commit, Text: s}, true
		}
	case "UpdateFormattedPreedit": // a(si) segments of text and format, cursor in bytes
		if len(b) == 2 {
			var sb strings.Builder
			if segs, ok := b[0].([][]any); ok {
				for _, seg := range segs {
					if len(seg) > 0 {
						s, _ := seg[0].(string)
						sb.WriteString(s)
					}
				}
			}
			cur, _ := b[1].(int32)
			s := sb.String()
			return Event{Kind: Preedit, Text: s, Cursor: clampByte(s, int(cur))}, true
		}
	case "ForwardKey":
		if len(b) == 3 {
			sym, _ := b[0].(uint32)
			st, _ := b[1].(uint32)
			rel, _ := b[2].(bool)
			return Event{Kind: Forward, Keysym: sym, State: st, Release: rel}, true
		}
	}
	return Event{}, false
}

func (f *fcitx) call(method string, args ...any) error {
	return f.ic.Call(fcitxIC+"."+method, 0, args...).Err
}

func (f *fcitx) Name() string                     { return "fcitx5" }
func (f *fcitx) FocusIn() error                   { return f.call("FocusIn") }
func (f *fcitx) FocusOut() error                  { return f.call("FocusOut") }
func (f *fcitx) Reset() error                     { return f.call("Reset") }
func (f *fcitx) Events() <-chan Event             { return f.events }
func (f *fcitx) SetCursor(x, y, w, h int32) error { return f.call("SetCursorRect", x, y, w, h) }

func (f *fcitx) ProcessKey(keysym, keycode, state uint32, release bool, t uint32) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keyTimeout)
	defer cancel()
	var took bool
	err := f.ic.CallWithContext(ctx, fcitxIC+".ProcessKeyEvent", 0, keysym, keycode, state, release, t).Store(&took)
	return took, err
}

func (f *fcitx) Close() error {
	var err error
	f.once.Do(func() {
		_ = f.call("DestroyIC")
		err = f.conn.Close()
	})
	return err
}
