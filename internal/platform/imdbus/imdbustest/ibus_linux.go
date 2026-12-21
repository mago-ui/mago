// Package imdbustest starts an IBus daemon for tests.
package imdbustest

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// StartIBus starts an ibus-daemon on a D-Bus session of its own, with its
// own config and cache and no panel: nothing it does reaches the user's
// session. It returns the bus address, and stops the daemon, its engines
// and the session when the test ends. It skips the test without IBus.
func StartIBus(t testing.TB) string {
	t.Helper()
	for _, bin := range []string{"dbus-run-session", "ibus-daemon"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not found", bin)
		}
	}
	dir := t.TempDir()
	addr := "unix:path=" + filepath.Join(dir, "ibus.sock")
	// A fresh cache has libpinyin build its dictionary first, longer
	// than IBus's default reply timeout.
	cmd := exec.Command("dbus-run-session", "--", "ibus-daemon", "--panel=disable", "--emoji-extension=disable",
		"--cache=none", "--timeout=120000", "--address="+addr)
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+filepath.Join(dir, "config"), "XDG_CACHE_HOME="+filepath.Join(dir, "cache"))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // stopping kills the engines too
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		time.Sleep(300 * time.Millisecond)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
		time.Sleep(200 * time.Millisecond)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // an engine started late
	})
	for start := time.Now(); time.Since(start) < 30*time.Second; time.Sleep(50 * time.Millisecond) {
		if c, err := dbus.Dial(addr); err == nil {
			ok := c.Auth(nil) == nil && c.Hello() == nil
			_ = c.Close()
			if ok {
				return addr
			}
		}
	}
	t.Skip("ibus-daemon did not come up")
	return ""
}
