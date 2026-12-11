// Package wayland is the Linux Wayland platform driver: a client of the
// Wayland wire protocol written from scratch in Go (no libwayland, no cgo).
//
// Windows are xdg-shell toplevels drawn through shared-memory buffers,
// with server-side decorations where the compositor offers them and
// fractional scaling through wp_fractional_scale_v1 and wp_viewporter.
// Keys go through the compositor's XKB keymap (package xkb) with
// client-side key repeat and Compose; text input methods come through
// zwp_text_input_v3; cursors through wp_cursor_shape_v1; the clipboard
// through wl_data_device; settings through xdg-desktop-portal.
//
// One goroutine (Driver.Run's) owns the connection: it dispatches
// compositor events and runs the application's calls, which arrive as
// functions. Frames follow wl_surface.frame callbacks.
package wayland
