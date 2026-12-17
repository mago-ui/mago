package wayland

import (
	"image"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/xkb"
)

func TestBatchEvents(t *testing.T) {
	var w platform.Window
	for _, c := range []struct {
		name string
		b    tiBatch
		last string
		want []platform.Event
	}{
		{"Mozc preedit", tiBatch{preedit: "にほ", begin: 6, end: 6}, "",
			[]platform.Event{platform.PreeditEvent{Text: "にほ", CaretStart: 6, CaretEnd: 6}}},
		{"Pinyin highlights all", tiBatch{preedit: "zhong", begin: 0, end: 5}, "zhon",
			[]platform.Event{platform.PreeditEvent{Text: "zhong", CaretStart: 0, CaretEnd: 5}}},
		{"hidden cursor", tiBatch{preedit: "ab", begin: -1, end: -1}, "",
			[]platform.Event{platform.PreeditEvent{Text: "ab", CaretStart: 2, CaretEnd: 2}}},
		{"commit replaces the preedit", tiBatch{commit: "日本"}, "にほん",
			[]platform.Event{platform.TextEvent{Text: "日本"}}},
		{"preedit dropped", tiBatch{}, "にほ",
			[]platform.Event{platform.PreeditEvent{}}},
		{"delete, commit, preedit in order", tiBatch{before: 3, commit: "x", preedit: "y", begin: 1, end: 1}, "",
			[]platform.Event{platform.DeleteSurroundingEvent{Before: 3}, platform.TextEvent{Text: "x"},
				platform.PreeditEvent{Text: "y", CaretStart: 1, CaretEnd: 1}}},
		{"nothing", tiBatch{}, "", nil},
	} {
		if got := c.b.events(w, c.last); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %#v\nwant %#v", c.name, got, c.want)
		}
	}
}

func TestTrimSurrounding(t *testing.T) {
	s, cur, anc := trimSurrounding("hello", 1, 3, 100)
	if s != "hello" || cur != 3 || anc != 1 {
		t.Errorf("short: %q %d %d", s, cur, anc)
	}
	long := strings.Repeat("я", 3000) // 6000 bytes
	for _, pos := range []int{0, 2000, 3000, 6000} {
		s, cur, anc = trimSurrounding(long, pos, pos, 1000)
		if len(s) > 1000 || !utf8.ValidString(s) || cur != anc || cur < 0 || cur > len(s) {
			t.Fatalf("at %d: %d bytes, cursor %d anchor %d", pos, len(s), cur, anc)
		}
		if len(s) < 998 {
			t.Errorf("at %d: only %d bytes kept", pos, len(s))
		}
	}
	// A selection longer than the limit keeps the cursor end.
	s, cur, anc = trimSurrounding(long, 0, 6000, 1000)
	if cur != len(s) || anc != cur {
		t.Errorf("huge selection: cursor %d anchor %d of %d", cur, anc, len(s))
	}
}

func TestContentTypeAndRect(t *testing.T) {
	if h, p := contentType(platform.InputPassword); p != purposePassword || h&hintSensitiveData == 0 {
		t.Errorf("password: %#x %d", h, p)
	}
	if h, _ := contentType(platform.InputMultiline); h != hintMultiline {
		t.Errorf("multiline: %#x", h)
	}
	if r := logicalRect(image.Rect(15, 30, 17, 75), 1.5); r != image.Rect(10, 20, 12, 50) {
		t.Errorf("rect %v", r)
	}
	if r := logicalRect(image.Rect(1, 1, 2, 3), 2); r != image.Rect(0, 0, 1, 2) {
		t.Errorf("rounding out: %v", r)
	}
}

func TestScrollFrame(t *testing.T) {
	var w platform.Window
	wheel := scrollFrame{source: sourceWheel, hasSource: true, value: [2]float64{15, 0}, value120: [2]int32{120, 0}, any: true}
	if e, ok := wheel.event(w, 1, 2, 2); !ok || e.Unit != platform.ScrollLines || e.DY != 1 || e.X != 1 {
		t.Errorf("wheel: %+v", e)
	}
	hires := scrollFrame{source: sourceWheel, hasSource: true, value: [2]float64{5, 0}, value120: [2]int32{40, 0}, any: true}
	if e, _ := hires.event(w, 0, 0, 1); e.DY != float32(40)/120 {
		t.Errorf("high-resolution wheel: %v", e.DY)
	}
	finger := scrollFrame{source: sourceFinger, hasSource: true, value: [2]float64{-3.5, 2}, any: true}
	if e, _ := finger.event(w, 0, 0, 2); e.Unit != platform.ScrollPixels || e.DY != -7 || e.DX != 4 || e.Phase != platform.PhaseUpdate {
		t.Errorf("finger: %+v", e)
	}
	stop := scrollFrame{source: sourceFinger, hasSource: true, stop: [2]bool{true, false}, any: true}
	if e, _ := stop.event(w, 0, 0, 1); e.Phase != platform.PhaseEnd {
		t.Errorf("stop: %+v", e)
	}
	if _, ok := (&scrollFrame{}).event(w, 0, 0, 1); ok {
		t.Error("empty frame gave an event")
	}
}

func TestKeyText(t *testing.T) {
	var w platform.Window
	sym := func(name string) uint32 {
		s, ok := xkb.KeysymFromName(name)
		if !ok {
			t.Fatalf("keysym %s", name)
		}
		return s
	}
	// Without Compose and with it, ordinary keys type their character.
	for _, c := range []*xkb.ComposeState{nil, composeState(t)} {
		got := keyText(c, w, sym("a"))
		if !reflect.DeepEqual(got, []platform.Event{platform.TextEvent{Text: "a"}}) {
			t.Errorf("plain key (compose %v): %#v", c != nil, got)
		}
		if got := keyText(c, w, sym("Cyrillic_ve")); len(got) != 1 || got[0].(platform.TextEvent).Text != "в" {
			t.Errorf("Cyrillic: %#v", got)
		}
		if got := keyText(c, w, sym("Return")); got != nil {
			t.Errorf("Return typed %#v", got)
		}
	}
	c := composeState(t)
	if got := keyText(c, w, sym("dead_acute")); !reflect.DeepEqual(got, []platform.Event{platform.PreeditEvent{Text: "´", CaretStart: 2, CaretEnd: 2}}) {
		t.Errorf("dead key: %#v", got)
	}
	if got := keyText(c, w, sym("e")); !reflect.DeepEqual(got, []platform.Event{platform.TextEvent{Text: "é"}}) {
		t.Errorf("composed: %#v", got)
	}
	keyText(c, w, sym("dead_grave"))
	if got := keyText(c, w, sym("1")); !reflect.DeepEqual(got, []platform.Event{platform.PreeditEvent{}}) {
		t.Errorf("canceled: %#v", got)
	}
}

func composeState(t *testing.T) *xkb.ComposeState {
	tbl, err := xkb.ParseCompose("<dead_acute> <e> : \"é\"\n<dead_grave> <a> : \"à\"\n", xkb.ComposeEnv{})
	if err != nil {
		t.Fatal(err)
	}
	return tbl.NewState()
}

func TestKeyMods(t *testing.T) {
	if m := keyMods(platform.ModNumLock, platform.KeyControlLeft, true); m != platform.ModCtrl|platform.ModNumLock {
		t.Errorf("Ctrl press: %v", m)
	}
	if m := keyMods(platform.ModCtrl, platform.KeyControlLeft, false); m != 0 {
		t.Errorf("Ctrl release: %v", m)
	}
	if m := keyMods(platform.ModShift, platform.KeyA, true); m != platform.ModShift {
		t.Errorf("A: %v", m)
	}
}
