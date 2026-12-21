package imdbus

import (
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform/imdbus/imdbustest"
)

// session types into a context of the private daemon with an engine.
type session struct {
	t   *testing.T
	c   Context
	log []Event
}

func newSession(t *testing.T, engine string) *session {
	addr := imdbustest.StartIBus(t)
	c, err := OpenIBus(addr, "mago-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if err := c.FocusIn(); err != nil {
		t.Fatal(err)
	}
	if err := SetIBusEngine(c, engine); err != nil {
		t.Skipf("engine %s: %v", engine, err)
	}
	s := &session{t: t, c: c}
	s.drain(500 * time.Millisecond)
	return s
}

func (s *session) key(sym uint32) {
	s.t.Helper()
	for _, rel := range []bool{false, true} {
		if _, err := s.c.ProcessKey(sym, 0, 0, rel, 0); err != nil {
			s.t.Fatal(err)
		}
	}
	s.drain(80 * time.Millisecond)
}

func (s *session) drain(quiet time.Duration) {
	for {
		select {
		case e := <-s.c.Events():
			s.log = append(s.log, e)
		case <-time.After(quiet):
			return
		}
	}
}

func (s *session) preedit() string {
	for i := len(s.log) - 1; i >= 0; i-- {
		if s.log[i].Kind == Preedit {
			return s.log[i].Text
		}
	}
	return ""
}

func (s *session) committed() string {
	var b strings.Builder
	for _, e := range s.log {
		if e.Kind == Commit {
			b.WriteString(e.Text)
		}
	}
	return b.String()
}

func TestIBusJapanese(t *testing.T) {
	s := newSession(t, "anthy")
	for _, r := range "nihongo" {
		s.key(uint32(r))
	}
	if p := s.preedit(); p != "にほんご" {
		t.Fatalf("preedit %q", p)
	}
	s.key(' ')
	if p := s.preedit(); p != "日本語" {
		t.Fatalf("converted %q", p)
	}
	s.key(0xff0d) // Return
	if c := s.committed(); c != "日本語" {
		t.Errorf("committed %q", c)
	}
}

func TestIBusChinese(t *testing.T) {
	s := newSession(t, "libpinyin")
	for _, r := range "zhongwen" {
		s.key(uint32(r))
	}
	s.key(' ')
	if c := s.committed(); c != "中文" {
		t.Errorf("committed %q (preedit %q)", c, s.preedit())
	}
}
