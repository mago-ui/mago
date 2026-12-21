package app

import (
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/headless"
	"github.com/mago-ui/mago/ui"
)

type rootFn func() ui.Node

func (f rootFn) Build() ui.Node { return f() }

// eventually waits for cond, checked under mu.
func eventually(t *testing.T, mu *sync.Mutex, cond func() bool, what string) {
	t.Helper()
	for range 3000 { // the first run on a machine indexes its fonts
		mu.Lock()
		ok := cond()
		mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestWindowServices runs an application on the headless driver: the
// window opens with the options' icon and app id, goes fullscreen
// through the Env and back, and the desktop opens links and file
// choosers.
func TestWindowServices(t *testing.T) {
	d := headless.New(headless.Config{})
	cancel := &headless.Cancel{}
	d.SetDialogs(cancel)
	var mu sync.Mutex
	// What the UI goroutine saw at its last build.
	var built, fullscreen bool
	var set func(bool)
	root := rootFn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			mu.Lock()
			built, fullscreen, set = true, cx.Env().Fullscreen, cx.Env().SetFullscreen
			mu.Unlock()
			return ui.Box{}
		})
	})
	icon := image.NewRGBA(image.Rect(0, 0, 16, 16))
	o := Options{Title: "t", AppID: "org.mago.test", Icon: icon, Fullscreen: true}
	done := make(chan error, 1)
	go func() {
		done <- d.Run(func() {
			if err := run(d, o, root); err != nil {
				t.Error(err)
			}
		})
	}()
	var w *headless.Window
	eventually(t, &mu, func() bool {
		if ws := d.Windows(); len(ws) > 0 {
			w = ws[0]
		}
		return w != nil
	}, "the window")
	if po := w.Options(); po.AppID != "org.mago.test" || po.Icon != icon || !po.Fullscreen {
		t.Errorf("window options %+v", po)
	}
	w.Resize(200, 100, 1)
	eventually(t, &mu, func() bool { d.Tick(); return built && set != nil }, "a build")
	mu.Lock()
	setFullscreen := set
	mu.Unlock()
	setFullscreen(true)
	eventually(t, &mu, func() bool { d.Tick(); return fullscreen }, "fullscreen in the Env")
	setFullscreen(false)
	eventually(t, &mu, func() bool { d.Tick(); return !fullscreen }, "leaving fullscreen")

	if err := ui.OpenURI("https://example.org/"); err != nil {
		t.Error(err)
	}
	if got := d.Opened(); !slices.Equal(got, []string{"https://example.org/"}) {
		t.Errorf("opened %q", got)
	}
	var paths []string
	chosen := false
	ui.ChooseFiles(ui.OpenOptions{Title: "Ключ", Filters: []ui.FileFilter{{Name: "PEM", Patterns: []string{"*.pem"}}}},
		func(p []string, err error) {
			mu.Lock()
			paths, chosen = p, true
			mu.Unlock()
			if err != nil {
				t.Error(err)
			}
		})
	eventually(t, &mu, func() bool { d.Tick(); return chosen }, "the chooser's answer")
	if len(paths) != 0 || len(cancel.Asked) != 1 || cancel.Asked[0].(platform.OpenOptions).Title != "Ключ" {
		t.Errorf("paths %q, asked %+v", paths, cancel.Asked)
	}

	w.RequestClose()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the application did not end")
	}
}
