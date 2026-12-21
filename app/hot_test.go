package app

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mago-ui/mago/internal/hot"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

// TestHotReload plays mago run: the window opens at the saved size, a
// value kept with ui.Keep comes back, and on "reload" the application
// saves both and returns.
func TestHotReload(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	state := filepath.Join(t.TempDir(), "state.json")
	b, _ := json.Marshal(hot.State{Window: hot.Window{Width: 300, Height: 200}, Kept: map[string]json.RawMessage{"count": []byte("41")}})
	if err := os.WriteFile(state, b, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(hot.EnvAddr, ln.Addr().String())
	t.Setenv(hot.EnvToken, "t")
	t.Setenv(hot.EnvState, state)

	d := headless.New(headless.Config{Scale: 2})
	var mu sync.Mutex
	count := 0
	root := rootFn(func() ui.Node {
		mu.Lock()
		defer mu.Unlock()
		ui.Keep("count", &count)
		return ui.Box{}
	})
	done := make(chan error, 1)
	go func() {
		done <- d.Run(func() {
			if err := run(d, Options{Title: "t", Width: 800, Height: 600}, root); err != nil {
				t.Error(err)
			}
		})
	}()
	c, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	if tok, _ := r.ReadString('\n'); tok != "t\n" {
		t.Errorf("token %q", tok)
	}
	var w *headless.Window
	eventually(t, &mu, func() bool {
		if ws := d.Windows(); len(ws) > 0 {
			w = ws[0]
		}
		d.Tick()
		return w != nil && count == 41
	}, "the window and the kept count")
	if line, _ := r.ReadString('\n'); line != "ready\n" {
		t.Errorf("after the first frame: %q", line)
	}
	if pw, ph, _ := w.Size(); pw != 600 || ph != 400 {
		t.Errorf("window %dx%d, want the saved 300x200 at scale 2", pw, ph)
	}
	mu.Lock()
	count++
	mu.Unlock()
	_, _ = c.Write([]byte("reload\n"))
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var saved hot.State
	b, _ = os.ReadFile(state)
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if string(saved.Kept["count"]) != "42" || saved.Window.Width != 300 || saved.Window.Height != 200 {
		t.Errorf("saved %+v, count %s", saved.Window, saved.Kept["count"])
	}
}
