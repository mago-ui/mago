package ui

import (
	"slices"

	"github.com/mago-ui/mago/internal/platform"
)

// SessionChange is something that happened to the user's session, which
// OnSession hears.
type SessionChange = platform.SessionChange

// Session changes.
const (
	// SessionLock: the screen locked. A program holding secrets may
	// forget them.
	SessionLock = platform.SessionLock
	// SessionUnlock: the user unlocked the screen.
	SessionUnlock = platform.SessionUnlock
	// SessionSleep: the computer is going to sleep, now.
	SessionSleep = platform.SessionSleep
	// SessionWake: it woke up. Connections may be gone.
	SessionWake = platform.SessionWake
)

// OnSession calls Do on the UI goroutine when the user's session
// changes, while it is in the tree: the screen locks or unlocks, the
// computer sleeps or wakes. Each OnSession in the window hears every
// change, in the order they were built; the window builds again after.
//
// The systems say: Windows (WTS session notifications, power
// broadcasts), macOS (NSWorkspace sleep and wake, the screen lock
// notifications) and Linux (logind's sleep and lock state, the screen
// saver's of GNOME and KDE). Where nothing says, nothing comes: a
// program does not rely on it alone to lock what it holds. Env.IdleTime
// tells how long the user has been away.
type OnSession struct {
	Do    func(SessionChange)
	Child Node
}

// NewElement implements Node.
func (OnSession) NewElement() Element { return &onSessionElem{} }

type onSessionElem struct {
	PassThrough
	do func(SessionChange)
}

func (e *onSessionElem) Update(cx *Ctx, n Node) {
	s := n.(OnSession)
	e.do = s.Do
	if !slices.Contains(cx.w.sessions, cx) {
		cx.w.sessions = append(cx.w.sessions, cx)
	}
	cx.SetChildren(s.Child)
}

// SessionChanged tells the window's OnSession nodes of a change to the
// session. Drivers of the window call it.
func (w *Window) SessionChanged(c SessionChange) {
	for _, cx := range slices.Clone(w.sessions) {
		if e, ok := cx.el.(*onSessionElem); ok && cx.mounted && e.do != nil {
			e.do(c)
		}
	}
	w.needBuild = true
}
