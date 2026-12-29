package portal

import (
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/mago-ui/mago/internal/platform"
)

const (
	login1      = "org.freedesktop.login1"
	login1Path  = "/org/freedesktop/login1"
	managerIf   = "org.freedesktop.login1.Manager"
	sessionIf   = "org.freedesktop.login1.Session"
	propsIf     = "org.freedesktop.DBus.Properties"
	gnomeSaver  = "org.gnome.ScreenSaver"
	freeSaver   = "org.freedesktop.ScreenSaver"
	mutterIdle  = "org.gnome.Mutter.IdleMonitor"
	mutterPath  = "/org/gnome/Mutter/IdleMonitor/Core"
	saverPath   = "/org/freedesktop/ScreenSaver"
	sleepSignal = managerIf + ".PrepareForSleep"
)

// SessionWatcher hears logind (sleep, the session's lock) on the system
// bus and the screen savers of GNOME and KDE on the session bus, and
// asks GNOME how long the user has been idle.
type SessionWatcher struct {
	sys, ses *dbus.Conn // either may be nil
	st       sessionState
	mu       sync.Mutex
}

// WatchSession connects to the buses it can and calls push, from
// another goroutine, with each change to the session. It fails only
// when it has neither bus.
func WatchSession(push func(platform.SessionChange)) (*SessionWatcher, error) {
	w := &SessionWatcher{}
	// A channel per bus: closing a connection closes its channel.
	listen := func(c *dbus.Conn) {
		sig := make(chan *dbus.Signal, 16)
		c.Signal(sig)
		go func() {
			for s := range sig {
				w.mu.Lock()
				ch, ok := w.st.signal(s)
				w.mu.Unlock()
				if ok {
					push(ch)
				}
			}
		}()
	}
	var firstErr error
	if c, err := dbus.ConnectSystemBus(); err == nil {
		var path dbus.ObjectPath
		m := c.Object(login1, login1Path)
		if m.Call(managerIf+".GetSession", 0, "auto").Store(&path) != nil {
			_ = m.Call(managerIf+".GetSessionByPID", 0, uint32(os.Getpid())).Store(&path)
		}
		w.st.session = path
		_ = c.AddMatchSignal(dbus.WithMatchInterface(managerIf), dbus.WithMatchMember("PrepareForSleep"))
		if path != "" {
			_ = c.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(propsIf),
				dbus.WithMatchMember("PropertiesChanged"))
			if v, err := c.Object(login1, path).GetProperty(sessionIf + ".LockedHint"); err == nil {
				w.st.locked, _ = v.Value().(bool)
			}
		}
		listen(c)
		w.sys = c
	} else {
		firstErr = err
	}
	if c, err := dbus.ConnectSessionBus(); err == nil {
		for _, iface := range []string{gnomeSaver, freeSaver} {
			_ = c.AddMatchSignal(dbus.WithMatchInterface(iface), dbus.WithMatchMember("ActiveChanged"))
		}
		listen(c)
		w.ses = c
	} else if firstErr == nil {
		firstErr = err
	}
	if w.sys == nil && w.ses == nil {
		return nil, firstErr
	}
	return w, nil
}

// IdleTime asks GNOME's idle monitor, then the freedesktop screen saver
// (which KDE has, but answers only on X11).
func (w *SessionWatcher) IdleTime() (time.Duration, bool) {
	if w.ses == nil {
		return 0, false
	}
	var ms uint64
	if w.ses.Object(mutterIdle, mutterPath).Call(mutterIdle+".GetIdletime", 0).Store(&ms) == nil {
		return time.Duration(ms) * time.Millisecond, true
	}
	var s uint32
	if w.ses.Object(freeSaver, saverPath).Call(freeSaver+".GetSessionIdleTime", 0).Store(&s) == nil {
		return time.Duration(s) * time.Second, true
	}
	return 0, false
}

// Close disconnects.
func (w *SessionWatcher) Close() {
	for _, c := range []*dbus.Conn{w.sys, w.ses} {
		if c != nil {
			_ = c.Close()
		}
	}
}

// sessionState turns signals into changes: a lock is one change, though
// logind and a screen saver may both tell it.
type sessionState struct {
	session dbus.ObjectPath // logind's session of the program
	locked  bool
}

func (s *sessionState) signal(sig *dbus.Signal) (platform.SessionChange, bool) {
	switch sig.Name {
	case sleepSignal:
		if len(sig.Body) == 1 {
			if start, ok := sig.Body[0].(bool); ok {
				if start {
					return platform.SessionSleep, true
				}
				return platform.SessionWake, true
			}
		}
	case propsIf + ".PropertiesChanged":
		if sig.Path != s.session || len(sig.Body) < 2 || sig.Body[0] != sessionIf {
			return 0, false
		}
		props, _ := sig.Body[1].(map[string]dbus.Variant)
		if v, ok := props["LockedHint"]; ok {
			if locked, ok := v.Value().(bool); ok {
				return s.lock(locked)
			}
		}
	case gnomeSaver + ".ActiveChanged", freeSaver + ".ActiveChanged":
		if len(sig.Body) == 1 {
			if active, ok := sig.Body[0].(bool); ok {
				return s.lock(active)
			}
		}
	}
	return 0, false
}

func (s *sessionState) lock(locked bool) (platform.SessionChange, bool) {
	if locked == s.locked {
		return 0, false
	}
	s.locked = locked
	if locked {
		return platform.SessionLock, true
	}
	return platform.SessionUnlock, true
}
