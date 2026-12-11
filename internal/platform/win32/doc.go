// Package win32 is the Windows platform driver: Win32 windows, keyboard,
// mouse, IMM32 input methods, software frames through DXGI, per-monitor
// DPI, the clipboard and system settings. No cgo: system DLLs are called
// through golang.org/x/sys/windows.
//
// The window thread (the goroutine in Driver.Run, locked to its OS thread)
// only pumps messages. The application draws on its own goroutine; frames
// are paced by DwmFlush on a third goroutine, so animations keep running
// while Windows sits in its modal move and resize loops.
package win32
