package cocoa

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// AppKit takes events on the main thread only: keep the main goroutine
// there, so that Run, called from main, runs on it.
func init() { runtime.LockOSThread() }

// Geometry and ranges; the type names make the Objective-C type
// encodings of the methods that take them.
type (
	// CGPoint is CoreGraphics' point.
	CGPoint struct{ X, Y float64 }
	// CGSize is CoreGraphics' size.
	CGSize struct{ Width, Height float64 }
	// CGRect is CoreGraphics' rectangle.
	CGRect struct {
		Origin CGPoint
		Size   CGSize
	}
	_NSRange struct{ Location, Length uint }
)

// objcSuper is struct objc_super: a receiver, and the class where the
// search for the method starts.
type objcSuper struct {
	receiver objc.ID
	class    objc.Class
}

const nsNotFound = 1<<63 - 1 // NSNotFound: NSIntegerMax

// Functions of the C frameworks.
var (
	cfDataCreate func(alloc uintptr, b unsafe.Pointer, n int) uintptr
	cfRelease    func(uintptr)

	cgColorSpaceCreateWithName         func(name uintptr) uintptr
	cgColorSpaceCreateDeviceRGB        func() uintptr
	cgDataProviderCreateWithCFData     func(data uintptr) uintptr
	cgDataProviderRelease              func(uintptr)
	cgImageCreate                      func(w, h, bitsPerComponent, bitsPerPixel, bytesPerRow int, space uintptr, info uint32, provider, decode uintptr, interpolate bool, intent int32) uintptr
	cgImageRelease                     func(uintptr)
	cgAssociateMouseAndMouseCursorPosn func(connected int32) int32
	// cgEventSourceSecondsSinceLastEventType(stateID, eventType) is the idle time.
	cgEventSourceSecondsSinceLastEventType func(state int32, kind uint32) float64

	dispatchAsyncF func(queue, ctx, fn uintptr)
	pthreadMainNP  func() int32

	objcMsgSendSuper func(super *objcSuper, cmd objc.SEL, arg objc.ID) uintptr

	dispatchMainQ uintptr // &_dispatch_main_q: dispatch_get_main_queue()
	srgb          uintptr // the sRGB color space, or device RGB
	runCallsFn    uintptr // C callback that runs the driver's calls
)

// bitmapBGRX is the renderer's pixel format for CGImageCreate: 32-bit
// little-endian words with the unused alpha first, B, G, R, X in memory.
const bitmapBGRX = 2<<12 | 6 // kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst

var (
	loadOnce sync.Once
	loadErr  error
)

// load opens the frameworks and registers the classes, once.
func load() error {
	loadOnce.Do(func() { loadErr = loadFrameworks() })
	return loadErr
}

func loadFrameworks() error {
	open := func(name string) (uintptr, error) {
		h, err := purego.Dlopen(name, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			return 0, fmt.Errorf("cocoa: load %s: %w", name, err)
		}
		return h, nil
	}
	const fw = "/System/Library/Frameworks/"
	libs := map[string]uintptr{}
	for _, n := range []string{"AppKit", "QuartzCore", "CoreGraphics", "CoreFoundation"} {
		h, err := open(fw + n + ".framework/" + n)
		if err != nil {
			return err
		}
		libs[n] = h
	}
	sys, err := open("/usr/lib/libSystem.B.dylib")
	if err != nil {
		return err
	}
	cf, cg := libs["CoreFoundation"], libs["CoreGraphics"]
	purego.RegisterLibFunc(&cfDataCreate, cf, "CFDataCreate")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&cgColorSpaceCreateWithName, cg, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgDataProviderCreateWithCFData, cg, "CGDataProviderCreateWithCFData")
	purego.RegisterLibFunc(&cgDataProviderRelease, cg, "CGDataProviderRelease")
	purego.RegisterLibFunc(&cgImageCreate, cg, "CGImageCreate")
	purego.RegisterLibFunc(&cgImageRelease, cg, "CGImageRelease")
	purego.RegisterLibFunc(&cgAssociateMouseAndMouseCursorPosn, cg, "CGAssociateMouseAndMouseCursorPosition")
	purego.RegisterLibFunc(&cgEventSourceSecondsSinceLastEventType, cg, "CGEventSourceSecondsSinceLastEventType")
	purego.RegisterLibFunc(&dispatchAsyncF, sys, "dispatch_async_f")
	purego.RegisterLibFunc(&pthreadMainNP, sys, "pthread_main_np")
	libobjc, err := open("/usr/lib/libobjc.A.dylib")
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&objcMsgSendSuper, libobjc, "objc_msgSendSuper")
	if dispatchMainQ, err = purego.Dlsym(sys, "_dispatch_main_q"); err != nil {
		return fmt.Errorf("cocoa: the main dispatch queue: %w", err)
	}
	if p, err := purego.Dlsym(cg, "kCGColorSpaceSRGB"); err == nil {
		srgb = cgColorSpaceCreateWithName(**(**uintptr)(unsafe.Pointer(&p))) // the symbol holds the name's reference
	}
	if srgb == 0 {
		srgb = cgColorSpaceCreateDeviceRGB()
	}
	runCallsFn = purego.NewCallback(func(uintptr) {
		if d := current(); d != nil {
			d.runCalls()
		}
	})
	return registerClasses()
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

// newObject returns [[name alloc] init], owned by the caller.
func newObject(name string) objc.ID { return class(name).Send(sel("alloc")).Send(sel("init")) }

func release(o objc.ID) {
	if o != 0 {
		o.Send(sel("release"))
	}
}

func retain(o objc.ID) objc.ID {
	if o != 0 {
		o.Send(sel("retain"))
	}
	return o
}

// nsString returns an autoreleased NSString of s.
func nsString(s string) objc.ID {
	if s == "" {
		return class("NSString").Send(sel("string"))
	}
	b := []byte(s)
	o := class("NSString").Send(sel("alloc")).Send(sel("initWithBytes:length:encoding:"),
		unsafe.Pointer(&b[0]), uint(len(b)), uint(4)) // NSUTF8StringEncoding
	runtime.KeepAlive(b)
	return o.Send(sel("autorelease"))
}

// goString reads an NSString or an NSAttributedString.
func goString(o objc.ID) string {
	if o == 0 {
		return ""
	}
	if objc.Send[bool](o, sel("isKindOfClass:"), class("NSAttributedString")) {
		o = o.Send(sel("string"))
	}
	n := objc.Send[uint](o, sel("lengthOfBytesUsingEncoding:"), uint(4))
	p := objc.Send[*byte](o, sel("UTF8String"))
	if p == nil || n == 0 {
		return ""
	}
	return string(unsafe.Slice(p, n))
}

// nsArray returns an autoreleased NSArray of the objects.
func nsArray(objs ...objc.ID) objc.ID {
	a := class("NSMutableArray").Send(sel("array"))
	for _, o := range objs {
		a.Send(sel("addObject:"), o)
	}
	return a
}

// each calls fn on every object of an NSArray.
func each(array objc.ID, fn func(objc.ID)) {
	n := objc.Send[uint](array, sel("count"))
	for i := range n {
		fn(array.Send(sel("objectAtIndex:"), i))
	}
}

// nsData returns an autoreleased NSData with a copy of b.
func nsData(b []byte) objc.ID {
	if len(b) == 0 {
		return class("NSData").Send(sel("data"))
	}
	return class("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&b[0]), uint(len(b)))
}

// goBytes copies the bytes of an NSData.
func goBytes(data objc.ID) []byte {
	if data == 0 {
		return nil
	}
	n := objc.Send[uint](data, sel("length"))
	p := objc.Send[*byte](data, sel("bytes"))
	if n == 0 || p == nil {
		return []byte{}
	}
	return append([]byte(nil), unsafe.Slice(p, n)...)
}

// pool runs fn in an autorelease pool.
func pool(fn func()) {
	p := newObject("NSAutoreleasePool")
	defer p.Send(sel("drain"))
	fn()
}

func isMainThread() bool { return pthreadMainNP() == 1 }
