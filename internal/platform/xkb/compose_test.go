package xkb

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"
)

type libcompose struct {
	tableFromLocale func(ctx uintptr, locale string, flags int32) uintptr
	tableFromBuffer func(ctx uintptr, buf string, n uintptr, locale string, format, flags int32) uintptr
	iterNew         func(t uintptr) uintptr
	iterNext        func(it uintptr) uintptr
	iterFree        func(it uintptr)
	entrySeq        func(e uintptr, n *uintptr) *uint32
	entrySym        func(e uintptr) uint32
	entryUTF8       func(e uintptr) *byte
	stateNew        func(t uintptr, flags int32) uintptr
	stateFeed       func(st uintptr, sym uint32) int32
	stateStatus     func(st uintptr) int32
	stateUTF8       func(st uintptr, buf *byte, n uintptr) int32
	stateSym        func(st uintptr) uint32
	stateReset      func(st uintptr)
}

func loadLibcompose(t *testing.T) (*libxkb, *libcompose) {
	l := loadLibxkb(t)
	h, err := dlopen("libxkbcommon.so.0")
	if err != nil {
		t.Skip(err)
	}
	var c libcompose
	reg := func(fn any, name string) { registerFunc(fn, h, name) }
	reg(&c.tableFromLocale, "xkb_compose_table_new_from_locale")
	reg(&c.tableFromBuffer, "xkb_compose_table_new_from_buffer")
	reg(&c.iterNew, "xkb_compose_table_iterator_new")
	reg(&c.iterNext, "xkb_compose_table_iterator_next")
	reg(&c.iterFree, "xkb_compose_table_iterator_free")
	reg(&c.entrySeq, "xkb_compose_table_entry_sequence")
	reg(&c.entrySym, "xkb_compose_table_entry_keysym")
	reg(&c.entryUTF8, "xkb_compose_table_entry_utf8")
	reg(&c.stateNew, "xkb_compose_state_new")
	reg(&c.stateFeed, "xkb_compose_state_feed")
	reg(&c.stateStatus, "xkb_compose_state_get_status")
	reg(&c.stateUTF8, "xkb_compose_state_get_utf8")
	reg(&c.stateSym, "xkb_compose_state_get_one_sym")
	reg(&c.stateReset, "xkb_compose_state_reset")
	return l, &c
}

func seqKey(seq []uint32) string {
	var b strings.Builder
	for _, s := range seq {
		fmt.Fprintf(&b, "%x ", s)
	}
	return b.String()
}

type result struct {
	str string
	sym uint32
}

func (c *libcompose) entries(t uintptr) map[string]result {
	m := map[string]result{}
	it := c.iterNew(t)
	for e := c.iterNext(it); e != 0; e = c.iterNext(it) {
		var n uintptr
		p := c.entrySeq(e, &n)
		seq := slices.Clone(unsafe.Slice(p, n))
		m[seqKey(seq)] = result{gostr(c.entryUTF8(e)), c.entrySym(e)}
	}
	c.iterFree(it)
	return m
}

func ourEntries(t *ComposeTable) map[string]result {
	m := map[string]result{}
	t.Entries(func(seq []uint32, str string, sym uint32) { m[seqKey(seq)] = result{str, sym} })
	return m
}

func compareEntries(t *testing.T, name string, want, got map[string]result) {
	t.Helper()
	bad := 0
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			if bad < 5 {
				t.Errorf("%s: sequence %s: got %+v (present %v), want %+v", name, k, g, ok, w)
			}
			bad++
		}
	}
	for k, g := range got {
		if _, ok := want[k]; !ok {
			if bad < 5 {
				t.Errorf("%s: extra sequence %s → %+v", name, k, g)
			}
			bad++
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d differences (xkbcommon %d sequences, ours %d)", name, bad, len(want), len(got))
	}
}

// compareFeeds types every sequence, then random keysyms, into both
// implementations and compares the status and result after each key.
func compareFeeds(t *testing.T, name string, c *libcompose, ref uintptr, ours *ComposeTable) {
	t.Helper()
	st := c.stateNew(ref, 0)
	cs := ours.NewState()
	var buf [64]byte
	step := func(sym uint32) bool {
		c.stateFeed(st, sym)
		cs.Feed(sym)
		ws, gs := ComposeStatus(c.stateStatus(st)), cs.Status()
		if ws != gs {
			t.Errorf("%s: keysym %#x: status %v, want %v", name, sym, gs, ws)
			return false
		}
		if ws == ComposeComposed {
			n := c.stateUTF8(st, &buf[0], uintptr(len(buf)))
			wstr, wsym := string(buf[:n]), c.stateSym(st)
			gstr, gsym := cs.Result()
			// get_one_sym gives the keysym, or the keysym of a
			// one-character string when no keysym is given.
			if gstr != wstr || (gsym != 0 && gsym != wsym) {
				t.Errorf("%s: keysym %#x: result %q %#x, want %q %#x", name, sym, gstr, gsym, wstr, wsym)
				return false
			}
		}
		return true
	}
	var alphabet []uint32
	seen := map[uint32]bool{}
	ok := true
	ours.Entries(func(seq []uint32, _ string, _ uint32) {
		for _, s := range seq {
			if !seen[s] {
				seen[s] = true
				alphabet = append(alphabet, s)
			}
		}
		if !ok {
			return
		}
		c.stateReset(st)
		cs.Reset()
		for _, s := range seq {
			if ok = step(s); !ok {
				return
			}
		}
	})
	alphabet = append(alphabet, 0xffe1, 0xfe03, 'a', 'Z', 0xff0d) // modifiers and plain keys
	slices.Sort(alphabet)
	rng := rand.New(rand.NewPCG(1, 2))
	c.stateReset(st)
	cs.Reset()
	feeds := 20000
	if fullCompare {
		feeds = 200000
	}
	for i := 0; i < feeds && ok; i++ {
		ok = step(alphabet[rng.IntN(len(alphabet))])
	}
}

func TestComposeAgainstXkbcommon(t *testing.T) {
	l, c := loadLibcompose(t)
	ctx := l.contextNew(0)
	home := t.TempDir() // no ~/.XCompose
	for _, loc := range []string{"en_US.UTF-8", "ru_RU.UTF-8", "fi_FI.UTF-8", "el_GR.UTF-8", "pt_BR.UTF-8", "km_KH.UTF-8", "ja_JP.UTF-8", "C.UTF-8"} {
		if os.Getenv("XCOMPOSEFILE") != "" {
			t.Skip("XCOMPOSEFILE is set")
		}
		ref := c.tableFromLocale(ctx, loc, 0)
		if ref == 0 {
			t.Errorf("%s: xkbcommon has no table", loc)
			continue
		}
		ours, path, err := LoadCompose(ComposeEnv{Locale: loc, Home: home, ConfigDir: home})
		if err != nil {
			t.Errorf("%s: %v", loc, err)
			continue
		}
		t.Logf("%s: %s, %d sequences", loc, path, ours.Len())
		compareEntries(t, loc, c.entries(ref), ourEntries(ours))
		compareFeeds(t, loc, c, ref, ours)
	}
}

// TestComposeRules checks overrides, prefix conflicts, escapes, includes
// and lines that must be skipped.
func TestComposeRules(t *testing.T) {
	l, c := loadLibcompose(t)
	dir := t.TempDir()
	inc := filepath.Join(dir, "inc")
	if err := os.WriteFile(inc, []byte("<Multi_key> <i> <n> : \"included\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `# comment
<dead_acute> <e>         : "é" eacute
<dead_acute> <e>         : "E-override"       # same sequence: last wins
<Multi_key> <a>          : "short"
<Multi_key> <a> <b>      : "longer"           # extends a leaf: overrides it
<Multi_key> <c> <d>      : "cd"
<Multi_key> <c>          : "prefix"           # prefix of existing ones: replaces them
<Multi_key> <q>          : "\"q\" \\ \x41\101\n"
<Multi_key> <k>          : Cyrillic_te        # keysym only
<Multi_key> <U0442>      : "unicode keysym"
<Multi_key> <nosuchsym>  : "unknown keysym, skipped"
<Multi_key> <z>          : "keysym unknown" nosuchsym
<Multi_key> <1> <2>      : "½"   onehalf
include "` + inc + `"
`
	ctx := l.contextNew(0)
	ref := c.tableFromBuffer(ctx, src, uintptr(len(src)), "C", 1, 0)
	if ref == 0 {
		t.Fatal("xkbcommon rejected the buffer")
	}
	ours, err := ParseCompose(src, ComposeEnv{Locale: "C", Home: dir})
	if err != nil {
		t.Fatal(err)
	}
	compareEntries(t, "rules", c.entries(ref), ourEntries(ours))
	compareFeeds(t, "rules", c, ref, ours)
}

// TestDeadKeys needs no libxkbcommon: the system en_US.UTF-8 table.
func TestDeadKeys(t *testing.T) {
	tbl, _, err := LoadCompose(ComposeEnv{Locale: "en_US.UTF-8", Home: t.TempDir(), ConfigDir: t.TempDir()})
	if err != nil {
		t.Skip(err)
	}
	type step struct {
		sym    uint32
		status ComposeStatus
	}
	const deadAcute, deadDiaeresis, multi, shift = 0xfe51, 0xfe57, 0xff20, 0xffe1
	cases := []struct {
		keys []step
		want string
	}{
		{[]step{{deadAcute, ComposeComposing}, {'e', ComposeComposed}}, "é"},
		{[]step{{deadAcute, ComposeComposing}, {shift, ComposeComposing}, {'E', ComposeComposed}}, "É"},
		{[]step{{deadDiaeresis, ComposeComposing}, {keysymNames["Cyrillic_ie"], ComposeComposed}}, "ё"},
		{[]step{{multi, ComposeComposing}, {'o', ComposeComposing}, {'c', ComposeComposed}}, "©"},
		{[]step{{deadAcute, ComposeComposing}, {'1', ComposeCanceled}, {'x', ComposeNothing}}, ""},
	}
	for _, tc := range cases {
		cs := tbl.NewState()
		for _, s := range tc.keys {
			cs.Feed(s.sym)
			if cs.Status() != s.status {
				t.Fatalf("%q: after %#x status %v, want %v", tc.want, s.sym, cs.Status(), s.status)
			}
		}
		if got, _ := cs.Result(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
