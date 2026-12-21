package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

// fakeDoctor is a Linux desktop with everything; tests take things away.
func fakeDoctor() (doctorEnv, map[string]string, map[string][]byte, map[string]bool) {
	env := map[string]string{"WAYLAND_DISPLAY": "wayland-0", "XDG_RUNTIME_DIR": "/run/user/1000"}
	files := map[string][]byte{
		"go.mod":                   []byte("module example.org/notes\n\nrequire github.com/mago-ui/mago v0.1.0\n"),
		"mago.yaml":                []byte("name: Notes\nid: org.example.notes\nicon: icon.png\nversion: 1.0.0\n"),
		"icon.png":                 nil,
		"/run/user/1000/wayland-0": nil,
	}
	names := map[string]bool{"org.freedesktop.portal.Desktop": true, "org.fcitx.Fcitx5": true, "org.freedesktop.secrets": true}
	e := doctorEnv{
		goos:      "linux",
		getenv:    func(k string) string { return env[k] },
		goVersion: func() (string, error) { return "go1.27.2", nil },
		readFile: func(p string) ([]byte, error) {
			if b, ok := files[p]; ok {
				return b, nil
			}
			return nil, os.ErrNotExist
		},
		stat: func(p string) error {
			if _, ok := files[p]; ok {
				return nil
			}
			return os.ErrNotExist
		},
		dial:     func(string, string) error { return errors.New("refused") },
		busNames: func() (map[string]bool, error) { return names, nil },
		family:   func(r rune) (string, bool) { return "Noto Sans", r != '中' },
	}
	return e, env, files, names
}

func runDoctor(e doctorEnv) (string, int) {
	var b bytes.Buffer
	code := doctor(e, &b)
	return b.String(), code
}

func TestDoctor(t *testing.T) {
	e, env, files, names := fakeDoctor()
	out, code := runDoctor(e)
	for _, want := range []string{"✓ Go 1.27.2", "✓ example.org/notes uses Mago", "✓ mago.yaml: Notes (org.example.notes) 1.0.0",
		"✓ Wayland session", "✓ Input method: Fcitx 5", "! No font for Chinese and Japanese"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if code != 0 {
		t.Errorf("exit %d with warnings only", code)
	}

	// Each missing thing, with its status and exit code.
	for _, c := range []struct {
		name    string
		breakIt func()
		want    string
		code    int
	}{
		{"old Go", func() { e.goVersion = func() (string, error) { return "go1.26.4", nil } }, "✗ Go 1.26.4 is older", 1},
		{"no Go", func() { e.goVersion = func() (string, error) { return "", errors.New("not found") } }, "✗ Go is not installed", 1},
		{"no icon", func() { delete(files, "icon.png") }, "✗ The icon icon.png", 1},
		{"short id", func() { files["mago.yaml"] = []byte("name: N\nid: notes\nicon: icon.png\nversion: 1\n") }, "! The id notes", 0},
		{"no yaml", func() { delete(files, "mago.yaml") }, "! No mago.yaml", 0},
		{"no Mago", func() { files["go.mod"] = []byte("module example.org/cli\n") }, "! example.org/cli does not use Mago", 0},
		{"no Wayland socket", func() { delete(files, "/run/user/1000/wayland-0") }, "✗ WAYLAND_DISPLAY is wayland-0, but its socket", 1},
		{"X11 not answering", func() { env["WAYLAND_DISPLAY"], env["DISPLAY"] = "", ":0" }, "✗ DISPLAY is :0, but no X server", 1},
		{"X11", func() {
			env["WAYLAND_DISPLAY"], env["DISPLAY"] = "", ":0"
			e.dial = func(_, addr string) error {
				if addr == "@/tmp/.X11-unix/X0" {
					return nil
				}
				return errors.New("no")
			}
		}, "✓ X11 session (:0)", 0},
		{"no session", func() { env["WAYLAND_DISPLAY"] = "" }, "✗ No graphical session", 1},
		{"no portal", func() { delete(names, "org.freedesktop.portal.Desktop") }, "! No xdg-desktop-portal", 0},
		{"IBus", func() { delete(names, "org.fcitx.Fcitx5"); env["IBUS_ADDRESS"] = "unix:path=/x" }, "✓ Input method: IBus", 0},
		{"no input method", func() { delete(names, "org.fcitx.Fcitx5") }, "! No input method", 0},
		{"no secrets", func() { delete(names, "org.freedesktop.secrets") }, "! No secret store", 0},
		{"no bus", func() { e.busNames = func() (map[string]bool, error) { return nil, errors.New("no bus") } }, "! No session D-Bus", 0},
		{"no fonts", func() { e.family = func(rune) (string, bool) { return "", false } }, "✗ No system fonts", 1},
		{"Windows", func() { e.goos = "windows"; env["WAYLAND_DISPLAY"] = "" }, "✓ Fonts", 0},
	} {
		e, env, files, names = fakeDoctor()
		c.breakIt()
		out, code := runDoctor(e)
		if !strings.Contains(out, c.want) || code != c.code {
			t.Errorf("%s: exit %d, want %d and %q in\n%s", c.name, code, c.code, c.want, out)
		}
	}
	if out, _ := runDoctor(func() doctorEnv { e, _, _, _ := fakeDoctor(); e.goos = "darwin"; return e }()); strings.Contains(out, "session") {
		t.Errorf("Linux checks on macOS:\n%s", out)
	}
}

func TestVersionAtLeast(t *testing.T) {
	for _, c := range []struct {
		v, min string
		want   bool
	}{{"1.27.2", "1.27", true}, {"1.27", "1.27", true}, {"1.26.9", "1.27", false}, {"1.28rc1", "1.27", true}, {"2.0", "1.27", true}} {
		if got := versionAtLeast(c.v, c.min); got != c.want {
			t.Errorf("versionAtLeast(%q, %q) = %v", c.v, c.min, got)
		}
	}
}

// The Go version doctor asks for is the one of Mago's go.mod.
func TestMinGo(t *testing.T) {
	b, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "\ngo "+minGo+"\n") {
		t.Errorf("minGo %s is not the go line of go.mod", minGo)
	}
}
