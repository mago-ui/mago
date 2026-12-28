package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a buffer the program's output and the test share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// fakeApp speaks mago run's protocol as app.Run does, without a window:
// it prints its message and a count it keeps, and on reload saves the
// count plus one and quits.
const fakeApp = `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
)

const msg = %q

func main() {
	var s struct{ Kept map[string]int ` + "`json:\"kept\"`" + ` }
	if b, err := os.ReadFile(os.Getenv("MAGO_HOT_STATE")); err == nil {
		json.Unmarshal(b, &s)
	}
	count := s.Kept["count"]
	fmt.Printf("%%s count %%d\n", msg, count)
	c, err := net.Dial("tcp", os.Getenv("MAGO_HOT"))
	if err != nil {
		panic(err)
	}
	fmt.Fprintln(c, os.Getenv("MAGO_HOT_TOKEN"))
	if msg != "three" { // the third one never says it is ready
		fmt.Fprintln(c, "ready")
	}
	bufio.NewReader(c).ReadString('\n')
	b, _ := json.Marshal(map[string]map[string]int{"kept": {"count": count + 1}})
	os.WriteFile(os.Getenv("MAGO_HOT_STATE"), b, 0o600)
}
`

func TestRunReload(t *testing.T) {
	if testing.Short() {
		t.Skip("builds programs")
	}
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/fake\n\ngo 1.21\n")
	write("main.go", fmt.Sprintf(fakeApp, "one"))
	t.Chdir(dir)
	t.Setenv("GOFLAGS", "")

	var out, errOut syncBuffer
	stop := make(chan struct{})
	code := make(chan int, 1)
	cfg := runConfig{poll: 30 * time.Millisecond, settle: 50 * time.Millisecond, quitWait: 2 * time.Second,
		readyWait: 3 * time.Second, stop: stop} // slow runners connect late
	go func() { code <- runWith(cfg, nil, &out, &errOut) }()
	wait := func(buf *syncBuffer, s string) {
		t.Helper()
		for start := time.Now(); time.Since(start) < 30*time.Second; time.Sleep(20 * time.Millisecond) {
			if strings.Contains(buf.String(), s) {
				return
			}
		}
		t.Fatalf("no %q in\n%s\n%s", s, out.String(), errOut.String())
	}
	wait(&out, "one count 0")
	time.Sleep(100 * time.Millisecond) // the program connects
	write("main.go", fmt.Sprintf(fakeApp, "two"))
	wait(&out, "two count 1")
	wait(&errOut, "window updated ")

	// A broken build leaves the program running.
	time.Sleep(100 * time.Millisecond)
	write("main.go", "package main\n\nfunc main() { undefined() }\n")
	wait(&errOut, "the build failed")
	if strings.Contains(out.String(), "count 2") {
		t.Error("restarted after a failed build")
	}
	// Tests do not count as a change.
	write("x_test.go", "package main\n")
	time.Sleep(200 * time.Millisecond)
	write("main.go", fmt.Sprintf(fakeApp, "three"))
	wait(&out, "three count 2")
	wait(&errOut, "restarted ") // without a ready, after readyWait

	close(stop)
	select {
	case c := <-code:
		if c != 130 {
			t.Errorf("exit %d", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("mago run did not stop")
	}
}
