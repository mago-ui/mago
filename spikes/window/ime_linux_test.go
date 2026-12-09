package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestIMEScene types into the ime scene with evdev key codes, as the
// Wayland keyboard does, through a private IBus, and saves what the window
// would show at key moments to out/ime-*.png.
func TestIMEScene(t *testing.T) {
	r, err := newIMERenderer(options{ibus: "private"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	waitFor(t, r, "IBus context", func() bool { return r.ctx != nil && r.engine == 1 })
	r.Focus(true)

	codes := map[rune]uint32{'n': 49, 'i': 23, 'h': 35, 'o': 24, 'g': 34, 'z': 44, 'w': 17, 'e': 18}
	tap := func(code uint32) {
		r.Key(code, 0, true, 0)
		r.Key(code, 0, false, 0)
		time.Sleep(60 * time.Millisecond)
	}
	typ := func(s string) {
		for _, c := range s {
			tap(codes[c])
		}
	}
	const space, enter, up, f3 = 57, 28, 103, 61

	typ("nihongo")
	waitFor(t, r, "preedit にほんご", func() bool { return r.preedit == "にほんご" })
	snapshot(t, r, "ime-1-preedit.png")
	tap(space)
	tap(space)
	waitFor(t, r, "candidates", func() bool { return len(r.cands) > 0 })
	snapshot(t, r, "ime-2-candidates.png")
	tap(up)
	tap(enter)
	waitFor(t, r, "commit 日本語", func() bool { return r.text == "日本語" })

	r.Key(f3, 0, true, 0)
	r.Key(f3, 0, false, 0)
	waitFor(t, r, "libpinyin", func() bool { return r.engine == 2 })
	typ("zhongwen")
	waitFor(t, r, "candidates 中文", func() bool { return len(r.cands) > 0 && r.cands[0] == "中文" })
	snapshot(t, r, "ime-3-pinyin.png")
	tap(space)
	waitFor(t, r, "commit 中文", func() bool { return r.text == "日本語中文" })
	snapshot(t, r, "ime-4-done.png")
}

// waitFor polls a condition on the renderer's state under its lock.
func waitFor(t *testing.T, r *imeRenderer, what string, ok func() bool) {
	t.Helper()
	for start := time.Now(); time.Since(start) < 60*time.Second; time.Sleep(20 * time.Millisecond) {
		r.mu.Lock()
		done := ok()
		r.mu.Unlock()
		if done {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func snapshot(t *testing.T, r *imeRenderer, name string) {
	t.Helper()
	const w, h = 720, 340
	buf := make([]byte, w*h*4)
	r.Invalidate()
	r.Render(buf, w*4, w, h, 1, 0, nil)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(buf); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = buf[i+2], buf[i+1], buf[i], 0xFF
	}
	path := filepath.Join("..", "out", name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
