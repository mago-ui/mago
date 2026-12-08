//go:build linux

package ibus

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	keyReturn = 0xff0d
	keySpace  = 0x20
	keyUp     = 0xff52
)

// session drives one input context against a private ibus-daemon.
type session struct {
	t   *testing.T
	ctx *Context
	log []Event
}

func newSession(t *testing.T, engine string) *session {
	t.Helper()
	d, err := StartPrivate()
	if err != nil {
		t.Skipf("no ibus: %v", err)
	}
	t.Cleanup(d.Stop)
	c, err := Dial(d.Address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ctx, err := c.NewContext("mago-test", CapPreeditText|CapLookupTable|CapFocus|CapAuxiliaryText)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.FocusIn(); err != nil {
		t.Fatal(err)
	}
	if err := ctx.SetEngine(engine); err != nil {
		t.Skipf("engine %s: %v", engine, err)
	}
	s := &session{t: t, ctx: ctx}
	s.drain(500 * time.Millisecond) // engine start-up chatter
	return s
}

// key presses and releases one key, then collects events until quiet.
func (s *session) key(keyval uint32) {
	s.t.Helper()
	for _, state := range []uint32{0, ReleaseMask} {
		if _, err := s.ctx.ProcessKeyEvent(keyval, 0, state); err != nil {
			s.t.Fatal(err)
		}
	}
	s.drain(80 * time.Millisecond)
}

func (s *session) typeText(str string) {
	for _, r := range str {
		s.key(uint32(r)) // ASCII keysyms equal their code points
	}
}

func (s *session) drain(quiet time.Duration) {
	for {
		select {
		case ev := <-s.ctx.Events:
			s.log = append(s.log, ev)
		case <-time.After(quiet):
			return
		}
	}
}

func (s *session) last(kind EventKind) (Event, bool) {
	for i := len(s.log) - 1; i >= 0; i-- {
		if s.log[i].Kind == kind {
			return s.log[i], true
		}
	}
	return Event{}, false
}

func (s *session) committed() string {
	var b strings.Builder
	for _, ev := range s.log {
		if ev.Kind == Commit {
			b.WriteString(ev.Text)
		}
	}
	return b.String()
}

// TestJapaneseAnthy: "nihongo" → preedit in hiragana → Space converts to
// kanji with a candidate list → Enter commits.
func TestJapaneseAnthy(t *testing.T) {
	s := newSession(t, "anthy")
	s.typeText("nihongo")
	pre, _ := s.last(Preedit)
	t.Logf("preedit after typing: %q", pre.Text)
	if pre.Text != "にほんご" {
		t.Fatalf("preedit = %q, want にほんご", pre.Text)
	}
	s.key(keySpace) // convert
	if pre, _ = s.last(Preedit); pre.Text != "日本語" {
		t.Fatalf("preedit after Space = %q, want 日本語", pre.Text)
	}
	s.key(keySpace) // second Space opens the candidate list and moves to the next candidate
	cands, ok := s.last(Candidates)
	t.Logf("candidates: %q (selected %d)", cands.Candidates, cands.Selected)
	if !ok || !slices.Contains(cands.Candidates, "日本語") {
		t.Fatalf("candidate list %q lacks 日本語", cands.Candidates)
	}
	s.key(keyUp) // back to the first candidate
	s.key(keyReturn)
	if got := s.committed(); got != "日本語" {
		t.Fatalf("committed %q, want 日本語", got)
	}
}

// TestChinesePinyin: "zhongwen" → candidate list with 中文 → Space commits
// the first candidate.
func TestChinesePinyin(t *testing.T) {
	s := newSession(t, "libpinyin")
	s.typeText("zhongwen")
	pre, _ := s.last(Preedit)
	cands, ok := s.last(Candidates)
	t.Logf("preedit %q, candidates %q", pre.Text, cands.Candidates)
	if !ok || !slices.Contains(cands.Candidates, "中文") {
		t.Fatalf("candidates %q do not include 中文", cands.Candidates)
	}
	s.key(keySpace)
	if got := s.committed(); got != "中文" {
		t.Fatalf("committed %q, want 中文", got)
	}
}
