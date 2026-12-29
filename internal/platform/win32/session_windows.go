package win32

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mago-ui/mago/internal/platform"
)

var (
	wtsapi32                                = windows.NewLazySystemDLL("wtsapi32.dll")
	procWTSRegisterSessionNotification      = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnRegisterSessionNotification    = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
	procRegisterSuspendResumeNotification   = user32.NewProc("RegisterSuspendResumeNotification")
	procUnregisterSuspendResumeNotification = user32.NewProc("UnregisterSuspendResumeNotification")
	procGetLastInputInfo                    = user32.NewProc("GetLastInputInfo")
	procGetTickCount                        = kernel32.NewProc("GetTickCount")
)

const (
	wmPowerBroadcast         = 0x0218
	wmWtsSessionChange       = 0x02B1
	wtsSessionLock           = 0x7
	wtsSessionUnlock         = 0x8
	pbtApmSuspend            = 0x4
	pbtApmResumeAutomatic    = 0x12
	notifyForThisSession     = 0
	deviceNotifyWindowHandle = 0
)

var _ platform.IdleTimer = (*Driver)(nil)

// watchSession asks for the session's lock and the computer's sleep at
// the message window, which gets no broadcasts. Window thread.
func (d *Driver) watchSession(hwnd uintptr) {
	if procWTSRegisterSessionNotification.Find() == nil {
		procWTSRegisterSessionNotification.Call(hwnd, notifyForThisSession)
	}
	if procRegisterSuspendResumeNotification.Find() == nil { // Windows 8 and later
		h, _, _ := procRegisterSuspendResumeNotification.Call(hwnd, deviceNotifyWindowHandle)
		d.powerNotify = h
	}
}

func (d *Driver) unwatchSession() {
	if procWTSUnRegisterSessionNotification.Find() == nil {
		procWTSUnRegisterSessionNotification.Call(d.msgHwnd)
	}
	if d.powerNotify != 0 {
		procUnregisterSuspendResumeNotification.Call(d.powerNotify)
		d.powerNotify = 0
	}
}

// sessionMessage turns the message window's session and power messages
// into events. Window thread.
func (d *Driver) sessionMessage(msg uint32, wParam uintptr) (uintptr, bool) {
	var c platform.SessionChange
	switch {
	case msg == wmWtsSessionChange && wParam == wtsSessionLock:
		c = platform.SessionLock
	case msg == wmWtsSessionChange && wParam == wtsSessionUnlock:
		c = platform.SessionUnlock
	case msg == wmPowerBroadcast && wParam == pbtApmSuspend:
		c = platform.SessionSleep
	case msg == wmPowerBroadcast && wParam == pbtApmResumeAutomatic:
		// Always sent on resume; PBT_APMRESUMESUSPEND follows only after
		// the user's input.
		c = platform.SessionWake
	case msg == wmPowerBroadcast:
		return 1, true
	default:
		return 0, false
	}
	d.q.Push(platform.SessionEvent{Change: c})
	if msg == wmPowerBroadcast {
		return 1, true
	}
	return 0, true
}

// IdleTime implements platform.IdleTimer: the time since the last
// input of the session, from GetLastInputInfo.
func (d *Driver) IdleTime() (time.Duration, bool) {
	info := struct{ size, time uint32 }{size: 8}
	if r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, false
	}
	now, _, _ := procGetTickCount.Call()
	return time.Duration(uint32(now)-info.time) * time.Millisecond, true // wraps after 49 days
}
