package main

// Cocoa window for the GPU spike: AppKit through purego/objc, a
// layer-hosting NSView with a CAMetalLayer that wgpu (Metal) renders into.
// The app drives its own loop: drain NSEvents without blocking, then draw;
// with FIFO present the CAMetalLayer paces frames to the display.
//
// Known limitation: during a live resize AppKit runs a nested event loop
// inside sendEvent, so frames stop until the mouse is released.

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type cgPoint struct{ X, Y float64 }
type cgSize struct{ W, H float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s+"\x00")
}

type cocoaWindow struct {
	app, window, view, layer objc.ID
	runLoopMode, distantPast objc.ID
	w, h                     int
	scale                    float64
	closed, resized          bool
	src                      surfaceSourceMetalLayer
	redraw                   func()
}

var current *cocoaWindow // for the delegate callback

func openWindow(title string, w, h int) (window, error) {
	for _, fw := range []string{"AppKit", "QuartzCore"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+fw+".framework/"+fw, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			return nil, fmt.Errorf("load %s: %w", fw, err)
		}
	}
	if _, err := objc.RegisterClass("MagoGPUWindowDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("windowWillClose:"), Fn: func(objc.ID, objc.SEL, objc.ID) { current.closed = true }},
		// Live resize runs AppKit's own event loop inside sendEvent:, so
		// poll does not return; draw from the resize notification instead.
		{Cmd: sel("windowDidResize:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			current.readSize()
			if current.redraw != nil {
				current.redraw()
			}
		}},
	}); err != nil {
		return nil, fmt.Errorf("register delegate: %w", err)
	}
	win := &cocoaWindow{}
	current = win
	win.app = objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	win.app.Send(sel("setActivationPolicy:"), 0) // regular app: Dock icon, can take focus

	const style = 1 | 2 | 4 | 8 // titled | closable | miniaturizable | resizable
	frame := cgRect{Size: cgSize{float64(w), float64(h)}}
	win.window = objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc")).
		Send(sel("initWithContentRect:styleMask:backing:defer:"), frame, uint(style), uint(2), false)
	win.window.Send(sel("setTitle:"), nsString(title))
	win.window.Send(sel("setReleasedWhenClosed:"), false)
	win.window.Send(sel("setDelegate:"), objc.ID(objc.GetClass("MagoGPUWindowDelegate")).Send(sel("alloc")).Send(sel("init")))

	// Layer-hosting view: set the layer first, then wantsLayer.
	win.view = win.window.Send(sel("contentView"))
	win.layer = objc.ID(objc.GetClass("CAMetalLayer")).Send(sel("layer"))
	if win.layer == 0 {
		return nil, fmt.Errorf("CAMetalLayer unavailable")
	}
	win.view.Send(sel("setLayer:"), win.layer)
	win.view.Send(sel("setWantsLayer:"), true)

	win.window.Send(sel("center"))
	win.window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	win.app.Send(sel("finishLaunching"))
	win.app.Send(sel("activateIgnoringOtherApps:"), true)

	// NSDefaultRunLoopMode's value; run loop modes compare by string value.
	win.runLoopMode = nsString("kCFRunLoopDefaultMode").Send(sel("retain"))
	win.distantPast = objc.ID(objc.GetClass("NSDate")).Send(sel("distantPast"))
	win.readSize()
	win.resized = false
	return win, nil
}

func (win *cocoaWindow) readSize() {
	s := objc.Send[float64](win.window, sel("backingScaleFactor"))
	b := objc.Send[cgRect](win.view, sel("bounds"))
	w, h := int(math.Round(b.Size.W*s)), int(math.Round(b.Size.H*s))
	if s != win.scale {
		win.scale = s
		win.layer.Send(sel("setContentsScale:"), s)
	}
	if w != win.w || h != win.h {
		win.w, win.h, win.resized = w, h, true
	}
}

func (win *cocoaWindow) poll() error {
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	const anyEvent = ^uint64(0) // NSEventMaskAny
	for {
		ev := win.app.Send(sel("nextEventMatchingMask:untilDate:inMode:dequeue:"), anyEvent, win.distantPast, win.runLoopMode, true)
		if ev == 0 {
			break
		}
		win.app.Send(sel("sendEvent:"), ev)
	}
	win.app.Send(sel("updateWindows"))
	win.readSize()
	return nil
}

func (win *cocoaWindow) pixelSize() (int, int) { return win.w, win.h }
func (win *cocoaWindow) shouldClose() bool     { return win.closed }

func (win *cocoaWindow) takeResize() bool {
	r := win.resized
	win.resized = false
	return r
}

func (win *cocoaWindow) setRedraw(f func()) { win.redraw = f }

func (win *cocoaWindow) describe() string {
	return fmt.Sprintf("Cocoa + CAMetalLayer, backingScaleFactor %.3g", win.scale)
}

func (win *cocoaWindow) surfaceSource() uintptr {
	win.src = surfaceSourceMetalLayer{chain: chainedStruct{sType: sTypeSurfaceSourceMetalLayer}, layer: uintptr(win.layer)}
	return uintptr(unsafe.Pointer(&win.src))
}
