package wayland

import (
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

// idleAfter is when the compositor says the user went idle: IdleTime
// is this much plus the time since. Below it, IdleTime says 0.
const idleAfter = time.Second

// idleState is what ext_idle_notification_v1 said.
type idleState struct {
	known bool      // the compositor has the protocol
	since time.Time // when it said idled; zero while the user is there
}

var _ platform.IdleTimer = (*Driver)(nil)

// watchIdle asks the compositor to say when the user goes idle and
// comes back (ext-idle-notify-v1): the input idle one of version 2,
// which inhibitors such as video players do not hold back. Loop
// goroutine, during setup.
func (d *Driver) watchIdle(registry uint32) {
	mgr := d.bind(registry, "ext_idle_notifier_v1", 1, 2, nil)
	if mgr == 0 {
		return
	}
	id := d.c.newObject(1, func(op uint16, _ *reader) {
		d.mu.Lock()
		defer d.mu.Unlock()
		switch op {
		case 0: // idled
			d.idle.since = time.Now().Add(-idleAfter)
		case 1: // resumed
			d.idle.since = time.Time{}
		}
	})
	op := uint16(1) // get_idle_notification
	if d.c.versions[mgr] >= 2 {
		op = 2 // get_input_idle_notification
	}
	_ = d.c.send(mgr, op, id, uint32(idleAfter/time.Millisecond), d.seat)
	d.mu.Lock()
	d.idle.known = true
	d.mu.Unlock()
}

// IdleTime implements platform.IdleTimer: what the compositor said, or
// the desktop on the session bus (GNOME).
func (d *Driver) IdleTime() (time.Duration, bool) {
	d.mu.Lock()
	st, sw := d.idle, d.session
	d.mu.Unlock()
	switch {
	case st.known && st.since.IsZero():
		return 0, true
	case st.known:
		return time.Since(st.since), true
	case sw != nil:
		return sw.IdleTime()
	}
	return 0, false
}
