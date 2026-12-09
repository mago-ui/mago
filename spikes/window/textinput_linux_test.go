package main

import (
	"encoding/binary"
	"fmt"
	"image"
	"strings"
	"testing"
)

// wlArgs encodes event arguments as the compositor sends them.
func wlArgs(args ...any) *wlReader {
	var b []byte
	for _, a := range args {
		switch v := a.(type) {
		case int:
			b = binary.LittleEndian.AppendUint32(b, uint32(int32(v)))
		case string:
			b = binary.LittleEndian.AppendUint32(b, uint32(len(v)+1))
			b = append(b, v...)
			b = append(b, 0)
			for len(b)%4 != 0 {
				b = append(b, 0)
			}
		}
	}
	return &wlReader{b}
}

// TestTextInputV3 replays what fcitx5 + Mozc sends for "nihon" → 日本 and
// checks the field and the requests sent back.
func TestTextInputV3(t *testing.T) {
	f, err := newIMEField("", []string{"sans-serif"})
	if err != nil {
		t.Fatal(err)
	}
	f.text = "ab"
	var sent []string
	ti := &textInputV3{field: f, scale: 2}
	ti.send = func(op uint16, args ...any) error {
		sent = append(sent, fmt.Sprint(op, args))
		return nil
	}
	f.caret = image.Rect(100, 40, 104, 96) // physical px at scale 2

	ti.handle(0, wlArgs(0)) // enter
	want := []string{"1 []", "3 [ab 2 2]", "4 [1]", "5 [0 0]", "6 [50 20 2 28]", "7 []"}
	if got := strings.Join(sent, "; "); got != strings.Join(want, "; ") {
		t.Fatalf("enter requests:\n got %s\nwant %s", got, strings.Join(want, "; "))
	}

	ti.handle(2, wlArgs("にほん", 9, 9))
	ti.handle(5, wlArgs(1))
	if f.preedit != "にほん" || f.preCursor != 3 || f.text != "ab" {
		t.Fatalf("after preedit: text %q preedit %q cursor %d", f.text, f.preedit, f.preCursor)
	}

	ti.handle(2, wlArgs("zhong wen", 0, 9)) // fcitx5 Pinyin highlights all of it
	ti.handle(5, wlArgs(1))
	if f.preCursor != 9 {
		t.Fatalf("pinyin preedit cursor %d, want 9", f.preCursor)
	}

	sent = nil
	ti.handle(3, wlArgs("日本"))
	ti.handle(5, wlArgs(1))
	if f.preedit != "" || f.text != "ab日本" {
		t.Fatalf("after commit: text %q preedit %q", f.text, f.preedit)
	}
	if got := strings.Join(sent, "; "); got != "3 [ab日本 8 8]; 4 [0]; 7 []" {
		t.Fatalf("state after commit: %s", got)
	}

	ti.handle(4, wlArgs(3, 0)) // delete one CJK char (3 bytes)
	ti.handle(5, wlArgs(2))
	if f.text != "ab日" {
		t.Fatalf("after delete: %q", f.text)
	}

	sent = nil
	ti.handle(1, wlArgs(0)) // leave
	if got := strings.Join(sent, "; "); got != "2 []; 7 []" {
		t.Fatalf("leave requests: %s", got)
	}
	if ti.serial != 4 { // enter, commit, delete, leave
		t.Fatalf("serial %d, want 4", ti.serial)
	}
}
