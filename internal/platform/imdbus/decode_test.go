package imdbus

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func ibusTextValue(s string) dbus.Variant {
	return dbus.MakeVariant([]any{"IBusText", map[string]dbus.Variant{}, s, dbus.MakeVariant(0)})
}

func TestDecodeIBus(t *testing.T) {
	e, ok := decodeIBus("UpdatePreeditText", []any{ibusTextValue("にほんご"), uint32(2), true})
	if !ok || e.Kind != Preedit || e.Text != "にほんご" || e.Cursor != 6 {
		t.Errorf("preedit %+v", e)
	}
	if e, _ := decodeIBus("UpdatePreeditText", []any{ibusTextValue("x"), uint32(1), false}); e.Text != "" {
		t.Errorf("hidden preedit %+v", e)
	}
	if e, ok := decodeIBus("CommitText", []any{ibusTextValue("日本語")}); !ok || e.Kind != Commit || e.Text != "日本語" {
		t.Errorf("commit %+v", e)
	}
	e, ok = decodeIBus("ForwardKeyEvent", []any{uint32(0xff0d), uint32(28), uint32(1<<30 | 1)})
	if !ok || e.Kind != Forward || e.Keycode != 36 || !e.Release || e.State != 1 {
		t.Errorf("forward %+v", e)
	}
	if _, ok := decodeIBus("UpdateLookupTable", nil); ok {
		t.Error("lookup table: the panel shows it")
	}
}

func TestDecodeFcitx(t *testing.T) {
	e, ok := decodeFcitx("UpdateFormattedPreedit", []any{[][]any{{"中", int32(8)}, {"wen", int32(0)}}, int32(3)})
	if !ok || e.Text != "中wen" || e.Cursor != 3 {
		t.Errorf("preedit %+v", e)
	}
	if e, _ := decodeFcitx("UpdateFormattedPreedit", []any{[][]any{{"中", int32(0)}}, int32(1)}); e.Cursor != 0 {
		t.Errorf("cursor inside a character: %+v", e)
	}
	if e, ok := decodeFcitx("CommitString", []any{"中文"}); !ok || e.Text != "中文" {
		t.Errorf("commit %+v", e)
	}
	if e, ok := decodeFcitx("ForwardKey", []any{uint32(0x61), uint32(1), false}); !ok || e.Keysym != 'a' || e.Keycode != 0 {
		t.Errorf("forward %+v", e)
	}
}

func TestIBusFile(t *testing.T) {
	for _, c := range []struct{ wayland, display, want string }{
		{"", ":0", "id-unix-0"}, {"", ":1.0", "id-unix-1"}, {"wayland-0", ":0", "id-unix-wayland-0"},
	} {
		if got := ibusFile("id", c.wayland, c.display); got != c.want {
			t.Errorf("ibusFile(%q, %q) = %q", c.wayland, c.display, got)
		}
	}
}
