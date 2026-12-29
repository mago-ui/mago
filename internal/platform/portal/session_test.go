package portal

import (
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/mago-ui/mago/internal/platform"
)

func TestSessionSignals(t *testing.T) {
	s := &sessionState{session: "/org/freedesktop/login1/session/_32"}
	props := func(path dbus.ObjectPath, locked bool) *dbus.Signal {
		return &dbus.Signal{Path: path, Name: propsIf + ".PropertiesChanged",
			Body: []any{sessionIf, map[string]dbus.Variant{"LockedHint": dbus.MakeVariant(locked)}, []string{}}}
	}
	saver := func(iface string, on bool) *dbus.Signal {
		return &dbus.Signal{Name: iface + ".ActiveChanged", Body: []any{on}}
	}
	steps := []struct {
		sig  *dbus.Signal
		want platform.SessionChange // 0 for none
	}{
		{&dbus.Signal{Name: sleepSignal, Body: []any{true}}, platform.SessionSleep},
		{&dbus.Signal{Name: sleepSignal, Body: []any{false}}, platform.SessionWake},
		{saver(freeSaver, true), platform.SessionLock},
		{props(s.session, true), 0},                             // the same lock, from logind
		{props("/org/freedesktop/login1/session/c2", false), 0}, // another session
		{props(s.session, false), platform.SessionUnlock},
		{saver(gnomeSaver, false), 0},
		{saver(gnomeSaver, true), platform.SessionLock},
		{&dbus.Signal{Name: sleepSignal, Body: []any{"no"}}, 0},
	}
	for i, st := range steps {
		got, ok := s.signal(st.sig)
		if !ok {
			got = 0
		}
		if got != st.want {
			t.Errorf("step %d (%s): %v, want %v", i, st.sig.Name, got, st.want)
		}
	}
}
