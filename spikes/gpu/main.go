// Spike 1.2: can we drive the GPU through wgpu-native without cgo?
//
// wgpu-native is loaded with purego (dlopen; LoadLibrary on Windows),
// optionally embedded in the binary and unpacked to the user cache
// (-tags wgpuembed). The window comes from the system: libwayland-client
// through purego on Linux, user32 on Windows, AppKit + CAMetalLayer on macOS.
// Each frame clears the surface and draws scissored rectangles; one of them
// moves, so dropped frames are visible.
//
//	gpu/fetch.sh [goos/goarch]                      # download wgpu-native into gpu/lib/<goos>_<goarch>
//	go run ./gpu                                    # one animated rectangle
//	go run ./gpu -rects 2000 -timeout 10s           # 2000 rectangles = 4000 calls/frame through purego
//	go build -tags wgpuembed -o out/gpu ./gpu       # single binary with the library inside
package main

import (
	"flag"
	"log"
	"math"
	"os"
	"runtime"
	"time"
)

// The window system and the GPU driver are used from one OS thread; on macOS
// it must be the main thread, so the lock happens before main runs.
func init() { runtime.LockOSThread() }

func main() {
	w := flag.Int("w", 960, "width")
	h := flag.Int("h", 600, "height")
	n := flag.Int("rects", 1, "number of rectangles per frame (1 = the moving square)")
	timeout := flag.Duration("timeout", 0, "close after this duration (0 = when the window is closed)")
	adapter := flag.String("adapter", "", "pick the adapter whose description contains this text, e.g. vulkan, d3d12, or a GPU name; gl asks for OpenGL (default: D3D12 on Windows, else wgpu's choice)")
	libPath := flag.String("lib", "", "path to libwgpu_native (default gpu/lib, or the embedded copy)")
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)

	start := time.Now()
	lib, from, err := loadWGPU(*libPath)
	if err != nil {
		log.Fatalf("load wgpu-native: %v", err)
	}
	embedded := ""
	if len(embeddedLib) > 0 {
		embedded = " (embedded, unpacked to cache)"
	}
	log.Printf("wgpu-native: %s%s in %v", from, embedded, time.Since(start).Round(time.Microsecond))
	bindWGPU(lib)

	win, err := openWindow("Mago — 1.2 GPU через wgpu без cgo", *w, *h)
	if err != nil {
		log.Fatal(err)
	}
	g, err := newGPU(win, *adapter)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("adapter: %s", g.info)
	log.Printf("surface: format 0x%X, %dx%d px, %s", g.format, g.width, g.height, win.describe())

	var deadline <-chan time.Time
	if *timeout > 0 {
		deadline = time.After(*timeout)
	}
	frames, first := 0, time.Duration(0)
	loopStart := time.Now()
	rects := make([]rect, 0, *n)
	drawing := false
	draw := func() {
		if drawing { // a present that pumps messages must not re-enter
			return
		}
		drawing = true
		defer func() { drawing = false }()
		if win.takeResize() {
			g.configure(win.pixelSize())
			log.Printf("resize: %dx%d px", g.width, g.height)
		}
		rects = layout(rects[:0], *n, g.width, g.height, time.Since(loopStart).Seconds())
		reconf, err := g.frame(0xFEF7FF, rects)
		if err != nil {
			log.Fatal(err)
		}
		if reconf {
			g.configure(g.width, g.height)
		}
		frames++
		if frames == 1 {
			first = time.Since(start)
			log.Printf("first frame presented %v after start", first.Round(time.Millisecond))
		}
	}
	win.setRedraw(func() {
		if pw, ph := win.pixelSize(); pw > 0 && ph > 0 {
			draw()
		}
	})
	for {
		select {
		case <-deadline:
			report(frames, time.Since(loopStart), first, g, *n)
			os.Exit(0)
		default:
		}
		if err := win.poll(); err != nil {
			log.Fatal(err)
		}
		if win.shouldClose() {
			log.Printf("close requested")
			report(frames, time.Since(loopStart), first, g, *n)
			return
		}
		if pw, ph := win.pixelSize(); pw == 0 || ph == 0 { // minimized: nothing to present
			time.Sleep(16 * time.Millisecond)
			continue
		}
		draw()
	}
}

// layout places n rectangles: the first is an 80 px square bouncing across
// the window, the rest a grid of small squares that pulse.
func layout(dst []rect, n, w, h int, t float64) []rect {
	const size = 80
	phase := math.Mod(t/3, 1)
	x := int((1 - math.Abs(2*phase-1)) * float64(w-size))
	dst = append(dst, rect{x, (h - size) / 2, size, size})
	if n <= 1 {
		return dst
	}
	cols := int(math.Ceil(math.Sqrt(float64(n-1) * float64(w) / float64(h))))
	cell := float64(w) / float64(cols)
	for i := range n - 1 {
		cx, cy := float64(i%cols)*cell, float64(i/cols)*cell
		s := cell * (0.35 + 0.25*math.Sin(t*3+float64(i)*0.37))
		dst = append(dst, rect{int(cx + (cell-s)/2), int(cy + (cell-s)/2), int(s), int(s)})
	}
	return dst
}

func report(frames int, d, first time.Duration, g *gpu, n int) {
	if frames == 0 {
		log.Printf("no frames")
		return
	}
	f := time.Duration(frames)
	log.Printf("done: %d frames in %v (%.1f fps), %d rects/frame", frames, d.Round(time.Millisecond),
		float64(frames)/d.Seconds(), n)
	log.Printf("per frame: CPU work %v (encode, submit, present), waiting for swapchain %v; first frame at %v",
		(g.work / f).Round(time.Microsecond), (g.acquire / f).Round(time.Microsecond), first.Round(time.Millisecond))
	log.Printf("encoding only: %v per frame, %d wgpu calls per frame, %v per call",
		(g.encode / f).Round(time.Microsecond), g.calls/frames, (g.encode / time.Duration(g.calls)).Round(time.Nanosecond))
}
