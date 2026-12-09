package main

// Wayland window through the system libwayland-client, loaded with purego.
//
// Spike 1.1 speaks the Wayland wire protocol in pure Go, but Vulkan (and so
// wgpu) needs a real `struct wl_display *` and `struct wl_surface *` from
// libwayland-client. So the GPU path dlopens the C library instead. Only
// non-variadic entry points are used (wl_proxy_marshal_array_flags), and the
// xdg-shell / xdg-decoration interface tables, which normally come from
// wayland-scanner output, are built here in C layout.

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// C layouts from wayland-util.h.
type wlMessage struct {
	name, signature *byte
	types           **wlInterface
}

type wlInterface struct {
	name        *byte
	version     int32
	methodCount int32
	methods     *wlMessage
	eventCount  int32
	_           int32
	events      *wlMessage
}

type wlArg uint64 // union wl_argument

var (
	wlDisplayConnect         func(name *byte) uintptr
	wlDisplayDisconnect      func(d uintptr)
	wlDisplayRoundtrip       func(d uintptr) int32
	wlDisplayDispatchPending func(d uintptr) int32
	wlDisplayFlush           func(d uintptr) int32
	wlDisplayPrepareRead     func(d uintptr) int32
	wlDisplayReadEvents      func(d uintptr) int32
	wlDisplayCancelRead      func(d uintptr)
	wlDisplayGetFd           func(d uintptr) int32
	wlProxyMarshalArrayFlags func(p uintptr, opcode uint32, iface uintptr, version, flags uint32, args *wlArg) uintptr
	wlProxyAddListener       func(p uintptr, impl *uintptr, data uintptr) int32

	wlRegistryInterface, wlCompositorInterface, wlSurfaceInterface uintptr
)

// keep holds Go memory that C keeps pointers to for the life of the process.
var keep runtime.Pinner

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	keep.Pin(&b[0])
	return &b[0]
}

type msg struct{ name, sig string }

func messages(ms []msg) *wlMessage {
	if len(ms) == 0 {
		return nil
	}
	out := make([]wlMessage, len(ms))
	for i, m := range ms {
		// One nil type per argument: libwayland only reads them for debug
		// output and for type checks that nil skips.
		types := make([]*wlInterface, len(m.sig)+1)
		keep.Pin(&types[0])
		out[i] = wlMessage{cstr(m.name), cstr(m.sig), &types[0]}
	}
	keep.Pin(&out[0])
	return &out[0]
}

func newInterface(name string, version int32, methods, events []msg) *wlInterface {
	i := &wlInterface{name: cstr(name), version: version, methodCount: int32(len(methods)),
		methods: messages(methods), eventCount: int32(len(events)), events: messages(events)}
	keep.Pin(i)
	return i
}

// xdg-shell (version 1 subset) and xdg-decoration.
var (
	xdgWmBaseInterface = newInterface("xdg_wm_base", 1,
		[]msg{{"destroy", ""}, {"create_positioner", "n"}, {"get_xdg_surface", "no"}, {"pong", "u"}},
		[]msg{{"ping", "u"}})
	xdgSurfaceInterface = newInterface("xdg_surface", 1,
		[]msg{{"destroy", ""}, {"get_toplevel", "n"}, {"get_popup", "n?oo"}, {"set_window_geometry", "iiii"}, {"ack_configure", "u"}},
		[]msg{{"configure", "u"}})
	xdgToplevelInterface = newInterface("xdg_toplevel", 1,
		[]msg{{"destroy", ""}, {"set_parent", "?o"}, {"set_title", "s"}, {"set_app_id", "s"},
			{"show_window_menu", "ouii"}, {"move", "ou"}, {"resize", "ouu"}, {"set_max_size", "ii"},
			{"set_min_size", "ii"}, {"set_maximized", ""}, {"unset_maximized", ""},
			{"set_fullscreen", "?o"}, {"unset_fullscreen", ""}, {"set_minimized", ""}},
		[]msg{{"configure", "iia"}, {"close", ""}})
	decoManagerInterface = newInterface("zxdg_decoration_manager_v1", 1,
		[]msg{{"destroy", ""}, {"get_toplevel_decoration", "no"}}, nil)
	toplevelDecoInterface = newInterface("zxdg_toplevel_decoration_v1", 1,
		[]msg{{"destroy", ""}, {"set_mode", "u"}, {"unset_mode", ""}},
		[]msg{{"configure", "u"}})
)

func loadWayland() error {
	lib, err := purego.Dlopen("libwayland-client.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	reg := func(fptr any, name string) { purego.RegisterLibFunc(fptr, lib, name) }
	reg(&wlDisplayConnect, "wl_display_connect")
	reg(&wlDisplayDisconnect, "wl_display_disconnect")
	reg(&wlDisplayRoundtrip, "wl_display_roundtrip")
	reg(&wlDisplayDispatchPending, "wl_display_dispatch_pending")
	reg(&wlDisplayFlush, "wl_display_flush")
	reg(&wlDisplayPrepareRead, "wl_display_prepare_read")
	reg(&wlDisplayReadEvents, "wl_display_read_events")
	reg(&wlDisplayCancelRead, "wl_display_cancel_read")
	reg(&wlDisplayGetFd, "wl_display_get_fd")
	reg(&wlProxyMarshalArrayFlags, "wl_proxy_marshal_array_flags")
	reg(&wlProxyAddListener, "wl_proxy_add_listener")
	for _, s := range []struct {
		dst  *uintptr
		name string
	}{{&wlRegistryInterface, "wl_registry_interface"}, {&wlCompositorInterface, "wl_compositor_interface"},
		{&wlSurfaceInterface, "wl_surface_interface"}} {
		if *s.dst, err = purego.Dlsym(lib, s.name); err != nil {
			return err
		}
	}
	return nil
}

func ifacePtr(i *wlInterface) uintptr { return uintptr(unsafe.Pointer(i)) }

// marshal sends a request; for constructors iface is the new object's type.
func marshal(p uintptr, opcode uint32, iface uintptr, version uint32, args ...wlArg) uintptr {
	if len(args) == 0 {
		args = []wlArg{0}
	}
	return wlProxyMarshalArrayFlags(p, opcode, iface, version, 0, &args[0])
}

func ptrArg(b *byte) wlArg { return wlArg(uintptr(unsafe.Pointer(b))) }

// listen attaches C callbacks made from Go funcs, in opcode order.
func listen(p uintptr, fns ...any) {
	impl := make([]uintptr, len(fns))
	for i, f := range fns {
		impl[i] = purego.NewCallback(f)
	}
	keep.Pin(&impl[0])
	wlProxyAddListener(p, &impl[0], 0)
}

// waylandWindow is an xdg toplevel whose wl_surface is handed to wgpu.
type waylandWindow struct {
	display, surface uintptr
	width, height    int // logical size from the compositor
	resized, closed  bool
	configured       bool
	decorations      string
	src              surfaceSourceWayland
}

func openWindow(title string, w, h int) (window, error) { return openWayland(title, w, h) }

func (w *waylandWindow) pixelSize() (int, int) { return w.width, w.height } // scale 1 in this spike
func (w *waylandWindow) shouldClose() bool     { return w.closed }
func (w *waylandWindow) describe() string      { return "Wayland, decorations " + w.decorations }

// setRedraw: Wayland has no modal loops, the main loop keeps running.
func (w *waylandWindow) setRedraw(func()) {}

func (w *waylandWindow) takeResize() bool {
	r := w.resized
	w.resized = false
	return r
}

func (w *waylandWindow) surfaceSource() uintptr {
	w.src = surfaceSourceWayland{chain: chainedStruct{sType: sTypeSurfaceSourceWaylandSurf}, display: w.display, surface: w.surface}
	return uintptr(unsafe.Pointer(&w.src))
}

func openWayland(title string, w, h int) (*waylandWindow, error) {
	if err := loadWayland(); err != nil {
		return nil, fmt.Errorf("libwayland-client: %w", err)
	}
	win := &waylandWindow{width: w, height: h}
	win.display = wlDisplayConnect(nil)
	if win.display == 0 {
		return nil, fmt.Errorf("wl_display_connect failed (WAYLAND_DISPLAY not set?)")
	}

	var compositor, wmBase, decoMgr uintptr
	var compVersion uint32
	registry := marshal(win.display, 1, wlRegistryInterface, 1, 0) // wl_display.get_registry
	listen(registry,
		func(_, reg uintptr, name uint32, iface *byte, version uint32) { // global
			bind := func(i uintptr, ver uint32) uintptr {
				return marshal(reg, 0, i, ver, wlArg(name), ptrArg(iface), wlArg(ver), 0)
			}
			switch goString(iface) {
			case "wl_compositor":
				compVersion = min(version, 4)
				compositor = bind(wlCompositorInterface, compVersion)
			case "xdg_wm_base":
				wmBase = bind(ifacePtr(xdgWmBaseInterface), 1)
			case "zxdg_decoration_manager_v1":
				decoMgr = bind(ifacePtr(decoManagerInterface), 1)
			}
		},
		func(_, _ uintptr, _ uint32) {}, // global_remove
	)
	wlDisplayRoundtrip(win.display)
	if compositor == 0 || wmBase == 0 {
		return nil, fmt.Errorf("compositor lacks wl_compositor or xdg_wm_base")
	}
	listen(wmBase, func(_, base uintptr, serial uint32) { marshal(base, 3, 0, 1, wlArg(serial)) }) // ping → pong

	win.surface = marshal(compositor, 0, wlSurfaceInterface, compVersion, 0) // create_surface
	xdgSurface := marshal(wmBase, 2, ifacePtr(xdgSurfaceInterface), 1, 0, wlArg(win.surface))
	listen(xdgSurface, func(_, s uintptr, serial uint32) {
		marshal(s, 4, 0, 1, wlArg(serial)) // ack_configure
		win.configured = true
	})
	toplevel := marshal(xdgSurface, 1, ifacePtr(xdgToplevelInterface), 1, 0)
	listen(toplevel,
		func(_, _ uintptr, w, h int32, _ uintptr) { // configure
			if w > 0 && h > 0 && (int(w) != win.width || int(h) != win.height) {
				win.width, win.height, win.resized = int(w), int(h), true
			}
		},
		func(_, _ uintptr) { win.closed = true }, // close
	)
	marshal(toplevel, 2, 0, 1, ptrArg(cstr(title)))          // set_title
	marshal(toplevel, 3, 0, 1, ptrArg(cstr("dev.mago.gpu"))) // set_app_id
	if decoMgr != 0 {
		deco := marshal(decoMgr, 1, ifacePtr(toplevelDecoInterface), 1, 0, wlArg(toplevel))
		listen(deco, func(_, _ uintptr, mode uint32) {
			win.decorations = map[uint32]string{1: "client-side", 2: "server-side"}[mode]
		})
		marshal(deco, 1, 0, 1, 2) // set_mode(server_side)
	}
	marshal(win.surface, 6, 0, compVersion) // commit
	for !win.configured {
		if wlDisplayRoundtrip(win.display) < 0 {
			return nil, fmt.Errorf("wayland connection failed during setup")
		}
	}
	return win, nil
}

// poll dispatches pending events without blocking.
func (w *waylandWindow) poll() error {
	for wlDisplayPrepareRead(w.display) != 0 {
		wlDisplayDispatchPending(w.display)
	}
	wlDisplayFlush(w.display)
	fds := []unix.PollFd{{Fd: wlDisplayGetFd(w.display), Events: unix.POLLIN}}
	if n, _ := unix.Poll(fds, 0); n > 0 {
		if wlDisplayReadEvents(w.display) < 0 {
			return fmt.Errorf("wayland connection lost")
		}
	} else {
		wlDisplayCancelRead(w.display)
	}
	if wlDisplayDispatchPending(w.display) < 0 {
		return fmt.Errorf("wayland protocol error")
	}
	return nil
}
