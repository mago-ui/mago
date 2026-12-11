package portal

import (
	"errors"

	"github.com/godbus/dbus/v5"

	"github.com/mago-ui/mago/internal/platform"
)

const (
	dest  = "org.freedesktop.portal.Desktop"
	path  = "/org/freedesktop/portal/desktop"
	iface = "org.freedesktop.portal.Settings"
)

// Watcher reads the settings and reports changes.
type Watcher struct {
	conn *dbus.Conn
	sig  chan *dbus.Signal
}

// Watch connects to the session bus. Read gives the settings; onChange,
// if not nil, is called from another goroutine with the new settings after
// every change.
func Watch(onChange func(platform.Settings)) (*Watcher, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	w := &Watcher{conn: conn}
	if onChange != nil {
		if err := conn.AddMatchSignal(dbus.WithMatchInterface(iface), dbus.WithMatchMember("SettingChanged")); err != nil {
			_ = conn.Close()
			return nil, err
		}
		w.sig = make(chan *dbus.Signal, 16)
		conn.Signal(w.sig)
		go func() {
			for range w.sig {
				if s, err := w.Read(); err == nil {
					onChange(s)
				}
			}
		}()
	}
	return w, nil
}

// Read reads the settings now.
func (w *Watcher) Read() (platform.Settings, error) {
	var all map[string]map[string]dbus.Variant
	err := w.conn.Object(dest, path).Call(iface+".ReadAll", 0, Namespaces).Store(&all)
	if err != nil {
		return platform.DefaultSettings, err
	}
	plain := map[string]map[string]any{}
	for ns, kv := range all {
		m := map[string]any{}
		for k, v := range kv {
			m[k] = v.Value()
		}
		plain[ns] = m
	}
	if len(plain) == 0 {
		return platform.DefaultSettings, errors.New("portal: no settings")
	}
	return Parse(plain), nil
}

// Close disconnects.
func (w *Watcher) Close() error { return w.conn.Close() }
