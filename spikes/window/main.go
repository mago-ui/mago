// Spike 1.1: can we open a native window on every OS without cgo?
//
// Each backend opens a window, draws a software-rendered frame every vsync
// (or timer tick), follows resizes and DPI changes, and exits when the user
// closes the window or after -timeout. Events are logged to stdout.
//
//	go run ./window                     # auto: Wayland if available, else X11
//	go run ./window -backend x11 -timeout 5s
//	GOOS=windows go build ./window      # Win32
//	GOOS=darwin  go build ./window      # Cocoa
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"time"
)

// options are shared by all backends.
type options struct {
	title   string
	width   int // logical size (device-independent pixels)
	height  int
	timeout time.Duration
	backend string
	scene   string // grid (spike 1.1) or m3 (spike 1.3)
	full    bool   // m3: redraw everything every frame
	ibus    string // ime: auto, session or private
	im      string // ime on Wayland: auto, text-input, ibus or none
	// textInput is set by the Wayland backend when the ime scene uses
	// text-input-v3 instead of IBus.
	textInput bool
	present   string // win32: paint or dc
}

// stats are reported by the backend on exit.
type stats struct {
	frames   int
	duration time.Duration
	render   time.Duration // time spent drawing frames
	present  time.Duration // time spent copying and sending them
	pixels   int64         // damaged pixels sent
}

func main() {
	var o options
	flag.StringVar(&o.title, "title", "Mago — spike 1.1 (окно без CGO)", "window title")
	flag.IntVar(&o.width, "w", 640, "logical width")
	flag.IntVar(&o.height, "h", 400, "logical height")
	flag.DurationVar(&o.timeout, "timeout", 0, "close automatically after this duration (0 = wait for the user)")
	flag.StringVar(&o.backend, "backend", "auto", "backend: auto, "+backendNames)
	flag.StringVar(&o.scene, "scene", "grid", "grid (spike 1.1 test pattern), m3 (spike 1.3 software renderer) or ime (spike 1.5 input method); m3 and ime: Linux")
	flag.BoolVar(&o.full, "full", false, "m3: redraw the whole frame every time (worst case)")
	flag.StringVar(&o.ibus, "ibus", "auto", "ime: auto (session IBus, else a private daemon), session or private")
	flag.StringVar(&o.im, "im", "auto", "ime on Wayland: auto (text-input-v3 if the compositor has it, else IBus), text-input, ibus or none (no input method: keys go to the field, dead keys and Compose by the app)")
	flag.StringVar(&o.present, "present", "dxgi", "win32: dxgi (D3D11 flip-model swap chain), paint (GDI StretchDIBits in WM_PAINT) or dc (GDI via GetDC + GdiFlush); GDI loses frames during live resize")
	flag.Parse()
	log.SetFlags(log.Lmicroseconds)

	st, err := run(o)
	for _, c := range cleanups {
		c()
	}
	if err != nil {
		log.Fatalf("error: %v", err)
	}
	if st.duration > 0 {
		log.Printf("done: %d frames in %v (%.1f fps)", st.frames, st.duration.Round(time.Millisecond),
			float64(st.frames)/st.duration.Seconds())
		if st.frames > 0 && st.render > 0 {
			n := time.Duration(st.frames)
			log.Printf("per frame: render %v, present %v, %d damaged px", (st.render / n).Round(time.Microsecond),
				(st.present / n).Round(time.Microsecond), st.pixels/int64(st.frames))
		}
	}
	os.Exit(0)
}

func eventf(format string, args ...any) { log.Printf("event: "+format, args...) }

// paint renders one frame into img. scale is the device scale factor; the
// frame contains 1-device-pixel lines to make wrong scaling visible.
func paint(img *image.RGBA, scale float64, t time.Duration) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	// Background: M3 surface tones with a vertical gradient.
	for y := range h {
		k := float64(y) / float64(max(h-1, 1))
		c := color.RGBA{uint8(0xFE - 0x10*k), uint8(0xF7 - 0x10*k), 0xFF, 0xFF}
		row := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for x := 0; x < w*4; x += 4 {
			row[x], row[x+1], row[x+2], row[x+3] = c.R, c.G, c.B, c.A
		}
	}
	// 1-device-pixel frame and a hairline grid every 50 logical px.
	line := color.RGBA{0x67, 0x50, 0xA4, 0xFF}
	for x := range w {
		img.SetRGBA(x, 0, line)
		img.SetRGBA(x, h-1, line)
	}
	for y := range h {
		img.SetRGBA(0, y, line)
		img.SetRGBA(w-1, y, line)
	}
	grid := color.RGBA{0xCA, 0xC4, 0xD0, 0xFF}
	step := 50 * scale
	for gx := step; gx < float64(w); gx += step {
		for y := 1; y < h-1; y++ {
			img.SetRGBA(int(gx), y, grid)
		}
	}
	for gy := step; gy < float64(h); gy += step {
		for x := 1; x < w-1; x++ {
			img.SetRGBA(x, int(gy), grid)
		}
	}
	// Moving 80×80 logical-px square: smooth motion shows dropped frames.
	size := int(80 * scale)
	phase := math.Mod(t.Seconds()/3, 1)
	px := int((1 - math.Abs(2*phase-1)) * float64(w-size))
	py := (h - size) / 2
	sq := color.RGBA{0x67, 0x50, 0xA4, 0xFF}
	for y := max(py, 0); y < min(py+size, h); y++ {
		for x := max(px, 0); x < min(px+size, w); x++ {
			img.SetRGBA(x, y, sq)
		}
	}
}

// sizeString formats logical and physical sizes for logs.
func sizeString(lw, lh int, scale float64) string {
	return fmt.Sprintf("%dx%d logical, %dx%d physical, scale %.3g", lw, lh,
		int(math.Round(float64(lw)*scale)), int(math.Round(float64(lh)*scale)), scale)
}
