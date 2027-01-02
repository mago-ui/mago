package ui

import (
	"errors"
	"image"
	"slices"
	"testing"
)

// TestOnClipboard: writes to the window's clipboard are heard at the
// next frame, by each OnClipboard in the tree, and only while it is.
func TestOnClipboard(t *testing.T) {
	heard, shown := 0, true
	h := newHarness(t, fn(func() Node {
		if !shown {
			return Box{}
		}
		return OnClipboard{Do: func() { heard++ }, Child: Box{Width: 10, Height: 10}}
	}), 100, 100)
	env := h.w.Env()
	if !env.ClipboardWatched {
		t.Error("the memory clipboard is not watched")
	}
	c := env.Clipboard.(*MemClipboard)
	_ = c.WriteText("a")
	if heard != 0 {
		t.Error("heard before the frame")
	}
	h.frame()
	if heard != 1 {
		t.Errorf("heard %d times", heard)
	}
	shown = false
	h.w.Invalidate()
	h.frame()
	_ = c.WriteText("b")
	h.frame()
	if heard != 1 {
		t.Errorf("heard out of the tree: %d", heard)
	}
}

func TestMemClipboard(t *testing.T) {
	c := &MemClipboard{}
	if _, err := c.ReadText(); !errors.Is(err, ErrNoData) {
		t.Errorf("empty: %v", err)
	}
	_ = WriteSecret(c, "пароль")
	if s, _ := c.ReadText(); s != "пароль" || !c.Secret() {
		t.Errorf("secret %q %v", s, c.Secret())
	}
	_ = c.WriteFiles([]string{"/a", "/b c"})
	if c.Secret() {
		t.Error("a secret after a write")
	}
	if f, _ := c.ReadFiles(); !slices.Equal(f, []string{"/a", "/b c"}) {
		t.Errorf("files %q", f)
	}
	if s, _ := c.ReadText(); s != "/a\n/b c" {
		t.Errorf("files as text %q", s)
	}
	if b, _ := c.Read(MIMEURIList); string(b) != "file:///a\r\nfile:///b%20c\r\n" {
		t.Errorf("uri list %q", b)
	}
	_ = c.WriteImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	if _, err := c.ReadFiles(); !errors.Is(err, ErrNoData) {
		t.Error("files after an image")
	}
	var asked []string
	_ = c.WriteLazy([]string{MIMEText, "application/x-test"}, func(m string) ([]byte, error) {
		asked = append(asked, m)
		return []byte("данные"), nil
	})
	if len(asked) != 0 || !slices.Equal(c.Types(), []string{MIMEText, "application/x-test"}) {
		t.Errorf("asked %v, types %v", asked, c.Types())
	}
	if s, _ := c.ReadText(); s != "данные" {
		t.Errorf("lazy text %q", s)
	}
	if b, _ := c.Read("application/x-test"); string(b) != "данные" || len(asked) != 2 {
		t.Errorf("lazy data %q, asked %v", b, asked)
	}
	// A plain Clipboard takes a secret as text.
	var plain plainClip
	_ = WriteSecret(&plain, "x")
	if plain.s != "x" {
		t.Error("secret not written as text")
	}
}

type plainClip struct{ s string }

func (p *plainClip) ReadText() (string, error) { return p.s, nil }
func (p *plainClip) WriteText(s string) error  { p.s = s; return nil }
