package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/text"
)

// TestReadmePictures compares the window with the pictures README.md
// shows.
func TestReadmePictures(t *testing.T) {
	fs := text.NewFonts()
	files, _ := filepath.Glob("../../text/testdata/fonts/*.[ot]tf")
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := fs.Add(data); err != nil {
			t.Fatal(err)
		}
	}
	fs.SetFallback(text.DefaultFallback("linux")...)
	for name, dark := range map[string]bool{"gallery-light": false, "gallery-dark": true} {
		w := magotest.New(t, &Gallery{dark: dark, darkSet: true}, magotest.Options{Width: 900, Height: 640, Dark: dark, Fonts: fs,
			Testdata: "../../docs/images"})
		w.Settle()
		w.Snapshot(name)
	}
}
