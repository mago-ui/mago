package ui

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestParseDrop(t *testing.T) {
	d := ParseDrop([]byte("file:///C:/Users/u/a%20b.txt\r\nfile://localhost/tmp/x\nfile://server/share/y\n# c\n\nhttps://e.org/\n"), "t")
	if want := []string{filepath.FromSlash("C:/Users/u/a b.txt"), filepath.FromSlash("/tmp/x")}; !slices.Equal(d.Paths, want) {
		t.Errorf("paths %q, want %q", d.Paths, want)
	}
	if len(d.URIs) != 4 || d.Text != "t" {
		t.Errorf("uris %q text %q", d.URIs, d.Text)
	}
	if got := string(URIList([]string{`C:\Users\u\a b.txt`, "/tmp/#1"})); got != "file:///C:/Users/u/a%20b.txt\r\nfile:///tmp/%231\r\n" {
		t.Errorf("URIList %q", got)
	}
	if back := ParseDrop(URIList([]string{"/tmp/#1", "/home/ü"}), ""); !slices.Equal(back.Paths, []string{filepath.FromSlash("/tmp/#1"), filepath.FromSlash("/home/ü")}) {
		t.Errorf("round trip %q", back.Paths)
	}
}
