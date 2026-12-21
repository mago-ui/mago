package hot

import (
	"bufio"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func reset() {
	kept.Lock()
	kept.vars, kept.restore = nil, nil
	kept.Unlock()
}

func TestKeep(t *testing.T) {
	reset()
	var n int
	Keep("n", &n) // outside mago run: nothing
	if Enabled() || kept.vars != nil {
		t.Fatal("kept outside mago run")
	}
	t.Setenv(EnvAddr, "127.0.0.1:1")
	t.Setenv(EnvState, filepath.Join(t.TempDir(), "state.json"))
	type note struct {
		Title string
		Tags  []string
	}
	n, notes := 7, []note{{"a", []string{"x"}}}
	Keep("n", &n)
	Keep("notes", &notes)
	if err := Save(Window{Width: 640, Height: 480}); err != nil {
		t.Fatal(err)
	}
	// The next run: one value kept before the state loads, one after.
	reset()
	var n2 int
	Keep("n", &n2)
	s, ok := Load()
	if !ok || s.Window.Width != 640 || n2 != 7 {
		t.Fatalf("load %+v %v, n %d", s, ok, n2)
	}
	var notes2 []note
	Keep("notes", &notes2)
	if len(notes2) != 1 || notes2[0].Tags[0] != "x" {
		t.Errorf("notes %+v", notes2)
	}
	if _, ok := Load(); ok {
		t.Error("the state loaded twice")
	}
}

func TestConnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	t.Setenv(EnvAddr, ln.Addr().String())
	t.Setenv(EnvToken, "secret")
	h, err := Connect()
	if err != nil {
		t.Fatal(err)
	}
	reload := h.Reload()
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	if tok, _ := r.ReadString('\n'); tok != "secret\n" {
		t.Errorf("token %q", tok)
	}
	h.Ready()
	h.Ready() // once
	if line, _ := r.ReadString('\n'); line != "ready\n" {
		t.Errorf("ready %q", line)
	}
	select {
	case <-reload:
		t.Fatal("reload before asked")
	case <-time.After(50 * time.Millisecond):
	}
	_, _ = c.Write([]byte("reload\n"))
	select {
	case <-reload:
	case <-time.After(2 * time.Second):
		t.Fatal("no reload")
	}
}
