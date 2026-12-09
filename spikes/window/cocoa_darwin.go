package main

// Cocoa backend through github.com/ebitengine/purego: the Objective-C
// runtime and CoreGraphics are loaded with dlopen at run time, classes are
// registered from Go. No cgo, no Xcode.
//
// HiDPI: the frame is rendered at backingScaleFactor; a Retina display gives
// scale 2, and moving the window to another display triggers
// viewDidChangeBackingProperties.

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const backendNames = "cocoa"

// Cocoa requires the main thread; main() runs on it as long as it is locked
// before the runtime has a chance to move the goroutine.
func init() { runtime.LockOSThread() }

type cgPoint struct{ X, Y float64 }
type cgSize struct{ W, H float64 }
type cgRect struct {
	Origin cgPoint
	Size   cgSize
}

// NSRect is CGRect on 64-bit macOS.
type NSRect = cgRect

var (
	cgColorSpaceCreateDeviceRGB  func() uintptr
	cgColorSpaceRelease          func(uintptr)
	cgDataProviderCreateWithData func(info uintptr, data unsafe.Pointer, size uintptr, release uintptr) uintptr
	cgDataProviderRelease        func(uintptr)
	cgImageCreate                func(w, h, bitsPerComponent, bitsPerPixel, bytesPerRow uintptr, space uintptr, bitmapInfo uint32, provider uintptr, decode uintptr, interpolate bool, intent int32) uintptr
	cgImageRelease               func(uintptr)
	cgContextDrawImage           func(ctx uintptr, r cgRect, img uintptr)
)

// BGRX in memory: 32-bit little-endian words with the unused alpha first,
// exactly the renderer's pixel format, so no conversion.
const bitmapBGRX = 2<<12 | 6 // kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), s+"\x00")
}

type cocoaState struct {
	o      options
	start  time.Time
	st     stats
	rend   renderer
	ime    textInput // non-nil for scenes that take text (ime)
	frame  []byte    // BGRX
	fw, fh int
	view   objc.ID
	window objc.ID
	scale  float64
}

var state *cocoaState

func run(o options) (stats, error) {
	if o.backend != "auto" && o.backend != "cocoa" {
		return stats{}, fmt.Errorf("unknown backend %q (have: %s)", o.backend, backendNames)
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
		return stats{}, fmt.Errorf("load AppKit: %w", err)
	}
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return stats{}, fmt.Errorf("load CoreGraphics: %w", err)
	}
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgColorSpaceRelease, cg, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cgDataProviderCreateWithData, cg, "CGDataProviderCreateWithData")
	purego.RegisterLibFunc(&cgDataProviderRelease, cg, "CGDataProviderRelease")
	purego.RegisterLibFunc(&cgImageCreate, cg, "CGImageCreate")
	purego.RegisterLibFunc(&cgImageRelease, cg, "CGImageRelease")
	purego.RegisterLibFunc(&cgContextDrawImage, cg, "CGContextDrawImage")

	state = &cocoaState{o: o, start: time.Now(), scale: 1}
	rend, err := newRenderer(o)
	if err != nil {
		return stats{}, err
	}
	state.rend = rend
	if ti, ok := rend.(textInput); ok {
		state.ime = ti
		ti.SetFocused(true)
	}
	if err := registerClasses(); err != nil {
		return stats{}, err
	}

	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), 0) // NSApplicationActivationPolicyRegular

	const style = 1 | 2 | 4 | 8 // titled | closable | miniaturizable | resizable
	frame := NSRect{Size: cgSize{float64(o.width), float64(o.height)}}
	window := objc.ID(objc.GetClass("NSWindow")).Send(sel("alloc"))
	window = window.Send(sel("initWithContentRect:styleMask:backing:defer:"), frame, uint(style), uint(2), false)
	window.Send(sel("setTitle:"), nsString(o.title))
	window.Send(sel("setReleasedWhenClosed:"), false)

	view := objc.ID(objc.GetClass("MagoView")).Send(sel("alloc")).Send(sel("init"))
	window.Send(sel("setContentView:"), view)
	delegate := objc.ID(objc.GetClass("MagoWindowDelegate")).Send(sel("alloc")).Send(sel("init"))
	window.Send(sel("setDelegate:"), delegate)
	state.view, state.window = view, window
	state.scale = objc.Send[float64](window, sel("backingScaleFactor"))
	eventf("cocoa: backingScaleFactor %.3g", state.scale)

	window.Send(sel("center"))
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	window.Send(sel("makeFirstResponder:"), view)
	app.Send(sel("activateIgnoringOtherApps:"), true)

	// ~60 Hz redraw; a real backend would use CVDisplayLink/CADisplayLink.
	target := objc.ID(objc.GetClass("MagoTimerTarget")).Send(sel("alloc")).Send(sel("init"))
	objc.ID(objc.GetClass("NSTimer")).Send(sel("scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:"),
		1.0/60, target, sel("tick:"), objc.ID(0), true)

	app.Send(sel("run")) // does not return; exit happens in finish()
	return state.st, nil
}

func finish(reason string) {
	eventf("%s", reason)
	st := state.st
	st.duration = time.Since(state.start)
	fmt.Printf("done: %d frames in %v (%.1f fps)\n", st.frames, st.duration.Round(time.Millisecond),
		float64(st.frames)/st.duration.Seconds())
	os.Exit(0)
}

func registerClasses() error {
	// NSTextInputClient (spike 1.5): AppKit's input context calls these while
	// the user composes with an input method. NSRange/NSRect results are
	// struct returns from Go callbacks, which purego supports on darwin.
	var protocols []*objc.Protocol
	if p := objc.GetProtocol("NSTextInputClient"); p != nil {
		protocols = append(protocols, p)
	}
	methods := append(textInputMethods(), []objc.MethodDef{
		{Cmd: sel("drawRect:"), Fn: viewDrawRect},
		{Cmd: sel("isOpaque"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: sel("viewDidChangeBackingProperties"), Fn: func(self objc.ID, _ objc.SEL) {
			s := objc.Send[float64](self.Send(sel("window")), sel("backingScaleFactor"))
			if s != state.scale {
				state.scale = s
				eventf("backing scale changed: %.3g", s)
			}
		}},
		{Cmd: sel("setFrameSize:"), Fn: func(self objc.ID, cmd objc.SEL, size cgSize) {
			objc.SendSuper[objc.ID](self, cmd, size)
			eventf("resize: %s", sizeString(int(size.W), int(size.H), state.scale))
		}},
		{Cmd: sel("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, ev objc.ID) {
			if state.ime != nil {
				self.Send(sel("inputContext")).Send(sel("handleEvent:"), ev)
				return
			}
			eventf("key down: keyCode %d", objc.Send[uint16](ev, sel("keyCode")))
		}},
		{Cmd: sel("mouseDown:"), Fn: func(_ objc.ID, _ objc.SEL, ev objc.ID) {
			p := objc.Send[cgPoint](ev, sel("locationInWindow"))
			eventf("mouse down at %.0f,%.0f", p.X, p.Y)
		}},
	}...)
	_, err := objc.RegisterClass("MagoView", objc.GetClass("NSView"), protocols, nil, methods)
	if err != nil {
		return fmt.Errorf("register MagoView: %w", err)
	}
	_, err = objc.RegisterClass("MagoWindowDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("windowWillClose:"), Fn: func(objc.ID, objc.SEL, objc.ID) { finish("close requested") }},
	})
	if err != nil {
		return fmt.Errorf("register MagoWindowDelegate: %w", err)
	}
	_, err = objc.RegisterClass("MagoTimerTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("tick:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			if state.o.timeout > 0 && time.Since(state.start) >= state.o.timeout {
				finish("timeout reached, closing")
			}
			state.view.Send(sel("setNeedsDisplay:"), true)
		}},
	})
	if err != nil {
		return fmt.Errorf("register MagoTimerTarget: %w", err)
	}
	return nil
}

// viewDrawRect renders the frame at backing resolution and blits it as a
// CGImage into the view's CGContext.
func viewDrawRect(self objc.ID, _ objc.SEL, _ NSRect) {
	bounds := objc.Send[NSRect](self, sel("bounds"))
	s := state.scale
	pw, ph := int(math.Round(bounds.Size.W*s)), int(math.Round(bounds.Size.H*s))
	if pw <= 0 || ph <= 0 {
		return
	}
	if pw != state.fw || ph != state.fh {
		state.frame, state.fw, state.fh = make([]byte, pw*ph*4), pw, ph
		state.rend.Invalidate()
	}
	state.rend.Render(state.frame, pw*4, pw, ph, s, time.Since(state.start), nil)

	gctx := objc.ID(objc.GetClass("NSGraphicsContext")).Send(sel("currentContext"))
	cgctx := uintptr(gctx.Send(sel("CGContext")))
	if cgctx == 0 {
		return
	}
	space := cgColorSpaceCreateDeviceRGB()
	defer cgColorSpaceRelease(space)
	provider := cgDataProviderCreateWithData(0, unsafe.Pointer(&state.frame[0]), uintptr(len(state.frame)), 0)
	defer cgDataProviderRelease(provider)
	img := cgImageCreate(uintptr(pw), uintptr(ph), 8, 32, uintptr(pw*4), space, bitmapBGRX, provider, 0, false, 0)
	defer cgImageRelease(img)
	// The view is not flipped, so CoreGraphics draws the image upright.
	cgContextDrawImage(cgctx, bounds, img)
	state.st.frames++
}
