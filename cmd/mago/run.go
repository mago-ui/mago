package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mago-ui/mago/internal/hot"
)

const runUsage = `Usage: mago run [package] [-- arguments]

Builds the package (the current folder by default) and runs it. When a
file of its module changes, it builds it again and restarts it: the
window keeps its size, and values the program keeps with ui.Keep come
back. A failed build leaves the running program as it is. The command
ends when the program does; Ctrl+C stops both.

The builds leave out the symbol table and debug information, which
makes linking faster: run the program under a debugger with go build.
`

// runConfig is what tests change.
type runConfig struct {
	poll      time.Duration // how often files are checked
	settle    time.Duration // quiet after a change before the build
	quitWait  time.Duration // how long a program gets to save and quit
	readyWait time.Duration // how long a restart waits for the window's first frame before it reports
	stop      <-chan struct{}
}

var defaultRunConfig = runConfig{poll: 100 * time.Millisecond, settle: 50 * time.Millisecond, quitWait: 3 * time.Second,
	readyWait: 5 * time.Second}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	cfg := defaultRunConfig
	cfg.stop = ctx.Done()
	return runWith(cfg, args, stdout, stderr)
}

func runWith(cfg runConfig, args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("run", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	if err := fl.Parse(args); err != nil {
		fmt.Fprint(stderr, runUsage)
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	pkg, progArgs := ".", fl.Args()
	if len(progArgs) > 0 && progArgs[0] != "--" {
		pkg, progArgs = progArgs[0], progArgs[1:]
	}
	if len(progArgs) > 0 && progArgs[0] == "--" {
		progArgs = progArgs[1:]
	}
	r, err := newRunner(cfg, pkg, progArgs, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "mago run: %v\n", err)
		return 1
	}
	defer r.close()
	return r.loop()
}

// runner builds and runs the program and restarts it on changes.
type runner struct {
	cfg            runConfig
	pkg            string
	args           []string
	root           string // the module's folder, watched
	dir            string // binaries and the state file
	stdout, stderr io.Writer

	ln    net.Listener
	token string
	conns chan net.Conn // programs that connected, by token
	ready chan net.Conn // programs whose window showed its first frame

	// The restart being timed: from the first change saved to the new
	// window's first frame.
	timing  bool
	savedAt time.Time
	built   time.Duration
	started time.Time

	child   *exec.Cmd
	conn    net.Conn      // the running program's connection, nil before it connects
	exited  chan struct{} // closes when the child exits
	exitErr error
	gen     int // binaries built
}

func newRunner(cfg runConfig, pkg string, args []string, stdout, stderr io.Writer) (*runner, error) {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOMOD: %w", err)
	}
	gomod := strings.TrimSpace(string(out))
	if gomod == "" || gomod == os.DevNull {
		return nil, errors.New("not in a Go module: run it in the folder of a program, as mago new makes")
	}
	dir, err := os.MkdirTemp("", "mago-run-")
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	r := &runner{cfg: cfg, pkg: pkg, args: args, root: filepath.Dir(gomod), dir: dir, stdout: stdout, stderr: stderr,
		ln: ln, token: hex.EncodeToString(tok), conns: make(chan net.Conn, 4), ready: make(chan net.Conn, 4)}
	go r.accept()
	return r, nil
}

func (r *runner) close() {
	_ = r.ln.Close()
	r.kill()
	_ = os.RemoveAll(r.dir)
}

// accept takes the connections of the programs that bring the token.
func (r *runner) accept() {
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		go func() {
			_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
			br := bufio.NewReader(c)
			line, err := br.ReadString('\n')
			if err != nil || strings.TrimSpace(line) != r.token {
				_ = c.Close()
				return
			}
			_ = c.SetReadDeadline(time.Time{})
			r.conns <- c
			for {
				line, err := br.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimSpace(line) == "ready" {
					r.ready <- c
				}
			}
		}()
	}
}

func (r *runner) binary(gen int) string {
	name := fmt.Sprintf("app-%d", gen)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(r.dir, name)
}

// build builds the program; it prints the compiler's errors and reports
// whether the build worked.
func (r *runner) build() (string, bool) {
	r.gen++
	bin := r.binary(r.gen)
	cmd := exec.Command("go", "build", "-ldflags=-s -w", "-buildvcs=false", "-o", bin, r.pkg)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(r.stderr, "mago run: the build failed; the program runs on as it was:\n%s", out.String())
		return "", false
	}
	return bin, true
}

// start runs a binary.
func (r *runner) start(bin string) error {
	cmd := exec.Command(bin, r.args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, r.stdout, r.stderr
	cmd.Env = append(os.Environ(), hot.EnvAddr+"="+r.ln.Addr().String(), hot.EnvToken+"="+r.token,
		hot.EnvState+"="+filepath.Join(r.dir, "state.json"))
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	r.child, r.conn, r.exited = cmd, nil, exited
	go func() {
		r.exitErr = cmd.Wait()
		close(exited)
	}()
	return nil
}

// kill stops the running program at once.
func (r *runner) kill() {
	if r.child == nil {
		return
	}
	_ = r.child.Process.Kill()
	<-r.exited
	r.child = nil
}

// restart asks the running program to save its state and quit, then
// starts bin. A program that does not answer (not a Mago application,
// or stuck) is killed.
func (r *runner) restart(bin string) error {
	if r.child != nil {
		if r.conn != nil {
			_, _ = r.conn.Write([]byte("reload\n"))
			select {
			case <-r.exited:
				r.child = nil
			case <-time.After(r.cfg.quitWait):
				fmt.Fprintln(r.stderr, "mago run: the program did not quit; it is stopped")
			}
			_ = r.conn.Close()
		}
		r.kill()
	}
	return r.start(bin)
}

// loop builds, runs, watches and rebuilds until the program ends by
// itself or the command is stopped.
func (r *runner) loop() int {
	files := r.scan()
	if bin, ok := r.build(); ok {
		if err := r.start(bin); err != nil {
			fmt.Fprintf(r.stderr, "mago run: %v\n", err)
			return 1
		}
	}
	tick := time.NewTicker(r.cfg.poll)
	defer tick.Stop()
	slow := time.NewTimer(time.Hour) // a program that never says it is ready
	slow.Stop()
	var changedAt time.Time // the first change not built yet
	for {
		var exited <-chan struct{}
		if r.child != nil {
			exited = r.exited
		}
		select {
		case <-r.cfg.stop:
			return 130
		case c := <-r.conns:
			if r.conn != nil {
				_ = r.conn.Close()
			}
			r.conn = c
		case c := <-r.ready:
			if c == r.conn && r.timing {
				r.timing = false
				slow.Stop()
				fmt.Fprintf(r.stderr, "mago run: rebuilt in %v, window updated %v after the save\n",
					r.built.Round(10*time.Millisecond), time.Since(r.savedAt).Round(10*time.Millisecond))
			}
		case <-slow.C:
			if r.timing {
				r.timing = false
				fmt.Fprintf(r.stderr, "mago run: rebuilt in %v, restarted %v after the save\n",
					r.built.Round(10*time.Millisecond), r.started.Sub(r.savedAt).Round(10*time.Millisecond))
			}
		case <-exited: // the program ended by itself: the window closed, or it failed
			r.child = nil
			var ee *exec.ExitError
			if errors.As(r.exitErr, &ee) {
				return ee.ExitCode()
			}
			return 0
		case <-tick.C:
			now := r.scan()
			if !sameFiles(files, now) {
				if changedAt.IsZero() {
					// The save: the newest change of a file, not when the
					// scan saw it.
					changedAt = time.Now()
					if t := changedTime(files, now); !t.IsZero() && t.Before(changedAt) {
						changedAt = t
					}
				}
				files = now
				continue // build when the files are quiet
			}
			if changedAt.IsZero() || time.Since(changedAt) < r.cfg.settle {
				continue
			}
			start := changedAt
			changedAt = time.Time{}
			bin, ok := r.build()
			if !ok {
				continue
			}
			built := time.Since(start)
			if err := r.restart(bin); err != nil {
				fmt.Fprintf(r.stderr, "mago run: %v\n", err)
				return 1
			}
			r.timing, r.savedAt, r.built, r.started = true, start, built, time.Now()
			slow.Reset(r.cfg.readyWait)
			_ = os.Remove(r.binary(r.gen - 1))
		}
	}
}

// fileStamp is what the watcher compares.
type fileStamp struct {
	mod  time.Time
	size int64
}

// scan lists the files of the module that make the program: all but
// tests, hidden folders, testdata and the folders of other modules.
func (r *runner) scan() map[string]fileStamp {
	files := map[string]fileStamp{}
	_ = filepath.WalkDir(r.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != r.root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			if p != r.root {
				if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
					return filepath.SkipDir // another module
				}
			}
			return nil
		}
		if strings.HasPrefix(name, ".") || strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "~") {
			return nil
		}
		if info, err := d.Info(); err == nil {
			files[p] = fileStamp{info.ModTime(), info.Size()}
		}
		return nil
	})
	return files
}

// changedTime returns the newest modification of the files that changed
// or appeared from a to b; zero if only files went away.
func changedTime(a, b map[string]fileStamp) time.Time {
	var t time.Time
	for k, v := range b {
		if a[k] != v && v.mod.After(t) {
			t = v.mod
		}
	}
	return t
}

func sameFiles(a, b map[string]fileStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
