package main

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/go-text/typesetting/shaping"
)

// coralPixels finds CoralPixels-Regular.ttf, a COLRv0 font from go-text's
// test data. Segoe UI Emoji on Windows 10 is COLRv0 as well, but cannot be
// redistributed.
func coralPixels(t *testing.T) []byte {
	t.Helper()
	path := os.Getenv("COLRV0_FONT")
	if path == "" {
		out, err := exec.Command("go", "env", "GOMODCACHE").Output()
		if err != nil {
			t.Skip("go env GOMODCACHE:", err)
		}
		matches, _ := filepath.Glob(filepath.Join(strings.TrimSpace(string(out)),
			"github.com/go-text/typesetting-utils@*/opentype/color/CoralPixels-Regular.ttf"))
		if len(matches) == 0 {
			t.Skip("CoralPixels-Regular.ttf not in the module cache; set COLRV0_FONT")
		}
		path = matches[len(matches)-1]
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}
	return data
}

// TestCOLRv0 checks that layered COLRv0 glyphs are drawn in palette colors.
// Before the PaintColrLayersResolved case they were silently skipped, which
// left every emoji blank on Windows 10.
func TestCOLRv0(t *testing.T) {
	face, err := font.ParseTTF(bytes.NewReader(coralPixels(t)))
	if err != nil {
		t.Fatal(err)
	}
	gid, ok := face.NominalGlyph('A')
	if !ok {
		t.Fatal("no glyph for 'A'")
	}
	paint, ok := face.COLR.Search(tables.GlyphID(gid))
	if !ok {
		t.Fatal("'A' has no COLR record")
	}
	layers, ok := paint.(tables.PaintColrLayersResolved)
	if !ok {
		t.Fatalf("'A' paint is %T, want COLRv0 layers", paint)
	}
	data, ok := face.GlyphData(gid).(font.GlyphColor)
	if !ok {
		t.Fatalf("GlyphData is %T, want GlyphColor", face.GlyphData(gid))
	}

	dst := image.NewRGBA(image.Rect(0, 0, 96, 96))
	const size = 64
	scale := float32(size) / float32(face.Upem())
	g := shaping.Glyph{GlyphID: gid}
	drawColorGlyph(dst, face, data, g, 16, 72, scale, color.RGBA{0, 0, 0, 255})

	ink, colors := 0, map[[3]uint8]bool{}
	for i := 0; i < len(dst.Pix); i += 4 {
		if dst.Pix[i+3] > 0 {
			ink++
			colors[[3]uint8{dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2]}] = true
		}
	}
	t.Logf("%d layers, %d inked px, %d distinct colors", len(layers), ink, len(colors))
	if ink < 100 {
		t.Fatalf("only %d inked pixels: COLRv0 glyph not drawn", ink)
	}
	if len(layers) > 1 && len(colors) < 2 {
		t.Fatalf("%d layers drawn in a single color", len(layers))
	}
}
