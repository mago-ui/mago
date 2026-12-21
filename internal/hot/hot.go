// Package hot carries an application's state across the restarts of
// mago run: the command rebuilds the program when a file changes, asks
// the running one to save its state and quit, and starts the new one,
// which restores it.
//
// The command passes the program three variables: the address it
// listens on (MAGO_HOT), a token the program sends back when it
// connects (MAGO_HOT_TOKEN) and the file the state goes to
// (MAGO_HOT_STATE). The program writes "ready" on the connection once its
// window shows its first frame; the command writes "reload" when the
// program must quit.
package hot

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
)

// The variables mago run sets.
const (
	EnvAddr  = "MAGO_HOT"
	EnvToken = "MAGO_HOT_TOKEN"
	EnvState = "MAGO_HOT_STATE"
)

// State is what a program saves before a reload.
type State struct {
	Window Window                     `json:"window"`
	Kept   map[string]json.RawMessage `json:"kept,omitempty"`
}

// Window is the window's state, in logical units.
type Window struct {
	Width, Height float32
	Fullscreen    bool
}

var kept struct {
	sync.Mutex
	vars    map[string]any
	restore map[string]json.RawMessage
}

// Enabled reports whether the program runs under mago run.
func Enabled() bool { return os.Getenv(EnvAddr) != "" }

// Load reads the state the previous run saved, once; ok is false if
// there is none. Values kept before and after get theirs.
func Load() (State, bool) {
	path := os.Getenv(EnvState)
	if !Enabled() || path == "" {
		return State{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return State{}, false
	}
	_ = os.Remove(path) // a crash must not bring it back twice
	var s State
	if json.Unmarshal(b, &s) != nil {
		return State{}, false
	}
	kept.Lock()
	defer kept.Unlock()
	kept.restore = s.Kept
	for k, v := range kept.vars {
		restore(k, v)
	}
	return s, true
}

// restore gives a kept value its saved one. kept is locked.
func restore(key string, ptr any) {
	if raw, ok := kept.restore[key]; ok {
		delete(kept.restore, key)
		_ = json.Unmarshal(raw, ptr) // a type that changed keeps its new value
	}
}

// Keep saves *ptr under key before a reload and restores it after, as
// JSON. It does nothing outside mago run. A key kept again points to the
// new variable.
func Keep(key string, ptr any) {
	if !Enabled() {
		return
	}
	kept.Lock()
	defer kept.Unlock()
	if kept.vars == nil {
		kept.vars = map[string]any{}
	}
	if _, again := kept.vars[key]; !again {
		restore(key, ptr)
	}
	kept.vars[key] = ptr
}

// Save writes the state for the next run.
func Save(w Window) error {
	path := os.Getenv(EnvState)
	if path == "" {
		return errors.New("hot: no state file")
	}
	s := State{Window: w, Kept: map[string]json.RawMessage{}}
	kept.Lock()
	for k, v := range kept.vars {
		if b, err := json.Marshal(v); err == nil {
			s.Kept[k] = b
		}
	}
	kept.Unlock()
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// Conn is the connection to mago run.
type Conn struct {
	c      net.Conn
	reload chan struct{}
	ready  sync.Once
}

// Connect connects to mago run.
func Connect() (*Conn, error) {
	c, err := net.Dial("tcp", os.Getenv(EnvAddr))
	if err != nil {
		return nil, err
	}
	if _, err := c.Write([]byte(os.Getenv(EnvToken) + "\n")); err != nil {
		_ = c.Close()
		return nil, err
	}
	h := &Conn{c: c, reload: make(chan struct{})}
	go func() {
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			if strings.TrimSpace(sc.Text()) == "reload" {
				close(h.reload)
				return
			}
		}
	}()
	return h, nil
}

// Reload closes when mago run asks the program to save its state and
// quit.
func (h *Conn) Reload() <-chan struct{} { return h.reload }

// Ready tells mago run the window shows its first frame, once: the
// command measures a restart up to it.
func (h *Conn) Ready() {
	h.ready.Do(func() { _, _ = h.c.Write([]byte("ready\n")) })
}
