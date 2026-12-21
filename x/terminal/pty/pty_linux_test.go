package pty

import (
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mago-ui/mago/x/terminal"
)

// TestShell runs sh in a pseudoterminal through the emulator: the
// program sees the size, and its colored output lands on the screen.
func TestShell(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	p, err := Start(exec.Command(sh, "-c", `stty size; printf '\033[31mred\033[0m\n'; read x; stty size`), 77, 19)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	term := terminal.New(77, 19)
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(term, p)
		close(done)
	}()
	waitFor := func(s string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(term.String(), s) {
			if time.Now().After(deadline) {
				t.Fatalf("no %q in\n%s", s, term.String())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor("19 77")
	waitFor("red")
	if l := term.Line(1); l.Cells[0].Fg != terminal.Indexed(1) {
		t.Errorf("red is %+v", l.Cells[0])
	}
	if err := p.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(p, "\n")
	waitFor("30 100")
	_ = p.Cmd.Wait()
}
