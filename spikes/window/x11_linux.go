package main

// X11 backend on top of github.com/jezek/xgb: a pure-Go implementation of
// the X11 wire protocol, so no libX11/libxcb and no cgo.

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func runX11(o options) (stats, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return stats{}, fmt.Errorf("connect to X server: %w", err)
	}
	defer conn.Close()

	setup := xproto.Setup(conn)
	screen := setup.DefaultScreen(conn)
	if !hasZPixmap32(setup, screen.RootDepth) {
		return stats{}, fmt.Errorf("root depth %d without a 32 bpp ZPixmap format is not supported by the spike", screen.RootDepth)
	}

	scale := xftScale(conn, screen.Root)
	eventf("x11: vendor %q, screen %dx%d, scale %.3g (Xft.dpi)", setup.Vendor, screen.WidthInPixels, screen.HeightInPixels, scale)

	atom := func(name string) xproto.Atom {
		r, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0
		}
		return r.Atom
	}
	wmProtocols, wmDelete := atom("WM_PROTOCOLS"), atom("WM_DELETE_WINDOW")
	netWMName, utf8 := atom("_NET_WM_NAME"), atom("UTF8_STRING")

	pw, ph := int(math.Round(float64(o.width)*scale)), int(math.Round(float64(o.height)*scale))
	wid, err := xproto.NewWindowId(conn)
	if err != nil {
		return stats{}, err
	}
	err = xproto.CreateWindowChecked(conn, screen.RootDepth, wid, screen.Root, 0, 0, uint16(pw), uint16(ph), 0,
		xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwEventMask,
		[]uint32{screen.WhitePixel, xproto.EventMaskExposure | xproto.EventMaskStructureNotify |
			xproto.EventMaskKeyPress | xproto.EventMaskButtonPress}).Check()
	if err != nil {
		return stats{}, fmt.Errorf("create window: %w", err)
	}
	xproto.ChangeProperty(conn, xproto.PropModeReplace, wid, wmProtocols, xproto.AtomAtom, 32, 1, u32le(uint32(wmDelete)))
	xproto.ChangeProperty(conn, xproto.PropModeReplace, wid, netWMName, utf8, 8, uint32(len(o.title)), []byte(o.title))
	xproto.ChangeProperty(conn, xproto.PropModeReplace, wid, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(o.title)), []byte(o.title))

	gc, err := xproto.NewGcontextId(conn)
	if err != nil {
		return stats{}, err
	}
	xproto.CreateGC(conn, gc, xproto.Drawable(wid), 0, nil)
	xproto.MapWindow(conn, wid)

	events := make(chan xgb.Event)
	errs := make(chan error, 1)
	go func() {
		for {
			ev, xerr := conn.WaitForEvent()
			switch {
			case ev == nil && xerr == nil:
				errs <- errors.New("X connection closed")
				return
			case xerr != nil:
				errs <- fmt.Errorf("X error: %v", xerr)
				return
			}
			events <- ev
		}
	}()

	var timeout <-chan time.Time
	if o.timeout > 0 {
		timeout = time.After(o.timeout)
	}
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()

	rend, err := newRenderer(o)
	if err != nil {
		return stats{}, err
	}
	w, h := pw, ph
	var tmp, frame []byte
	start := time.Now()
	var st stats
	mapped, verified := false, false
	maxBytes := int(setup.MaximumRequestLength) * 4

	for {
		select {
		case err := <-errs:
			return st, err
		case <-timeout:
			eventf("timeout reached, closing")
			st.duration = time.Since(start)
			return st, nil
		case ev := <-events:
			switch e := ev.(type) {
			case xproto.MapNotifyEvent:
				mapped = true
				eventf("mapped")
			case xproto.UnmapNotifyEvent:
				mapped = false
			case xproto.ConfigureNotifyEvent:
				if int(e.Width) != w || int(e.Height) != h {
					w, h = int(e.Width), int(e.Height)
					eventf("resize: %s", sizeString(int(float64(e.Width)/scale), int(float64(e.Height)/scale), scale))
				}
			case xproto.ExposeEvent:
				rend.Invalidate() // no backing store: the server lost the pixels
			case xproto.ClientMessageEvent:
				if e.Type == wmProtocols && xproto.Atom(e.Data.Data32[0]) == wmDelete {
					eventf("close requested by window manager")
					st.duration = time.Since(start)
					return st, nil
				}
			case xproto.KeyPressEvent:
				eventf("key press: keycode %d", e.Detail)
			case xproto.ButtonPressEvent:
				eventf("button %d at %d,%d", e.Detail, e.EventX, e.EventY)
			}
		case <-ticker.C:
			if !mapped {
				continue
			}
			if len(frame) != w*h*4 {
				frame = make([]byte, w*h*4)
				rend.Invalidate()
			}
			t0 := time.Now()
			damage := rend.Render(frame, w*4, w, h, scale, time.Since(start), nil)
			t1 := time.Now()
			for _, r := range damage {
				tmp = putRect(conn, xproto.Drawable(wid), gc, screen.RootDepth, r, frame, w*4, maxBytes, tmp)
			}
			st.render += t1.Sub(t0)
			st.pixels += int64(area(damage))
			// Round trip: throttles to what the server can take and surfaces errors.
			if _, err := xproto.GetInputFocus(conn).Reply(); err != nil {
				return st, err
			}
			st.present += time.Since(t1)
			st.frames++
			if !verified {
				verified = true
				if err := verifyReadback(conn, xproto.Drawable(wid), w, h, frame); err != nil {
					eventf("readback: FAILED: %v", err)
				} else {
					eventf("readback: window pixels match the rendered frame")
				}
			}
		}
	}
}

// putRect uploads rectangle r of a BGRX frame in horizontal bands that fit
// the server's maximum request size (no BIG-REQUESTS needed). tmp is reused.
func putRect(conn *xgb.Conn, d xproto.Drawable, gc xproto.Gcontext, depth byte, r image.Rectangle,
	pix []byte, stride, maxBytes int, tmp []byte) []byte {
	const header = 24
	rowBytes := r.Dx() * 4
	rows := max(1, (maxBytes-header)/rowBytes)
	for y := r.Min.Y; y < r.Max.Y; y += rows {
		n := min(rows, r.Max.Y-y)
		tmp = tmp[:0]
		for yy := y; yy < y+n; yy++ {
			o := yy*stride + r.Min.X*4
			tmp = append(tmp, pix[o:o+rowBytes]...)
		}
		xproto.PutImage(conn, xproto.ImageFormatZPixmap, d, gc, uint16(r.Dx()), uint16(n),
			int16(r.Min.X), int16(y), 0, depth, tmp)
	}
	return tmp
}

// verifyReadback reads a block from the middle of the window and compares
// it with what was uploaded.
func verifyReadback(conn *xgb.Conn, d xproto.Drawable, w, h int, frame []byte) error {
	const n = 32
	x0, y0 := (w-n)/2, (h-n)/2
	r, err := xproto.GetImage(conn, xproto.ImageFormatZPixmap, d, int16(x0), int16(y0), n, n, 0xFFFFFFFF).Reply()
	if err != nil {
		return err
	}
	for y := range n {
		got := r.Data[y*n*4 : (y+1)*n*4]
		want := frame[((y0+y)*w+x0)*4 : ((y0+y)*w+x0+n)*4]
		for i := 0; i < len(got); i += 4 {
			if !bytes.Equal(got[i:i+3], want[i:i+3]) { // ignore the X (padding) byte
				return fmt.Errorf("pixel (%d,%d): got %v want %v", x0+i/4, y0+y, got[i:i+3], want[i:i+3])
			}
		}
	}
	return nil
}

func hasZPixmap32(setup *xproto.SetupInfo, depth byte) bool {
	for _, f := range setup.PixmapFormats {
		if f.Depth == depth && f.BitsPerPixel == 32 {
			return true
		}
	}
	return false
}

// xftScale reads Xft.dpi from the RESOURCE_MANAGER property: the de facto
// HiDPI setting on X11 (GNOME, KDE and XWayland set it).
func xftScale(conn *xgb.Conn, root xproto.Window) float64 {
	r, err := xproto.GetProperty(conn, false, root, xproto.AtomResourceManager, xproto.AtomString, 0, 1<<16).Reply()
	if err != nil {
		return 1
	}
	for line := range strings.SplitSeq(string(r.Value), "\n") {
		if v, ok := strings.CutPrefix(line, "Xft.dpi:"); ok {
			if dpi, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && dpi > 0 {
				return dpi / 96
			}
		}
	}
	return 1
}

func u32le(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }
