// Package x11 is the Linux X11 platform driver: a client of the X11
// protocol through github.com/jezek/xgb, in pure Go (no libX11 or libxcb,
// no cgo), like the Wayland driver.
//
// Windows are drawn by PutImage from the software renderer's frame, in
// bands that fit the server's request size, only where the frame
// changed. Keys go through the core keyboard mapping, with the XKB group
// in the events' state (XkbUseExtension), detectable auto-repeat, and
// Compose from package xkb. The clipboard is the CLIPBOARD selection,
// with INCR transfers for large data. Settings, file dialogs and links
// come from xdg-desktop-portal, as on Wayland. Windows that draw their
// own title bar move, resize and show the window menu through the
// window manager (_NET_WM_MOVERESIZE, _GTK_SHOW_WINDOW_MENU).
//
// One goroutine (Driver.Run's) owns the windows: it handles the server's
// events and runs the application's calls, which arrive as functions.
package x11
