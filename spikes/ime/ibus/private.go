//go:build linux

package ibus

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Daemon is an ibus-daemon started for tests and demos, isolated from the
// user's session: its own D-Bus session (dbus-run-session), its own config
// and cache directories (dconf writes there too), no panel. Nothing it does
// is visible to other apps. The config component stays on: libpinyin exits
// without it.
type Daemon struct {
	Address string
	cmd     *exec.Cmd
	dir     string
}

// StartPrivate launches the daemon. Engines start lazily on SetEngine; a
// fresh cache makes libpinyin build its user dictionary first, which can
// exceed ibus's default 15 s reply timeout, so it is raised.
//
// StartPrivate launches the daemon and waits until its socket accepts
// connections.
func StartPrivate() (*Daemon, error) {
	for _, bin := range []string{"dbus-run-session", "ibus-daemon"} {
		if _, err := exec.LookPath(bin); err != nil {
			return nil, fmt.Errorf("%s not found: %w", bin, err)
		}
	}
	dir, err := os.MkdirTemp("", "mago-ibus-")
	if err != nil {
		return nil, err
	}
	sock := filepath.Join(dir, "ibus.sock")
	addr := "unix:path=" + sock
	cmd := exec.Command("dbus-run-session", "--", "ibus-daemon",
		"--panel=disable", "--emoji-extension=disable", "--cache=none", "--timeout=120000", "--address="+addr)
	cmd.Env = append(os.Environ(),
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"),
		"XDG_CACHE_HOME="+filepath.Join(dir, "cache"),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // stop kills engines too
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	d := &Daemon{Address: addr, cmd: cmd, dir: dir}
	for start := time.Now(); time.Since(start) < 30*time.Second; time.Sleep(50 * time.Millisecond) {
		if c, err := Dial(addr); err == nil {
			c.Close()
			return d, nil
		}
	}
	d.Stop()
	return nil, fmt.Errorf("ibus-daemon did not come up at %s", addr)
}

// Stop kills the daemon, its engines and the private session bus. The whole
// process group gets SIGTERM, then SIGKILL: ibus-daemon outlives SIGTERM to
// dbus-run-session otherwise.
func (d *Daemon) Stop() {
	if p := d.cmd.Process; p != nil {
		syscall.Kill(-p.Pid, syscall.SIGTERM)
		time.Sleep(300 * time.Millisecond)
		syscall.Kill(-p.Pid, syscall.SIGKILL)
		d.cmd.Wait()
		// An engine that was still being spawned can join the group after
		// the first signal: sweep once more.
		time.Sleep(200 * time.Millisecond)
		syscall.Kill(-p.Pid, syscall.SIGKILL)
	}
	os.RemoveAll(d.dir)
}
