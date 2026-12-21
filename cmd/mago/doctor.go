package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	pathpkg "path"
	"runtime"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/mago-ui/mago/text"
)

// minGo is the Go version Mago needs: the go line of its go.mod.
const minGo = "1.27"

// status is how a check came out.
type status uint8

const (
	ok   status = iota // works
	warn               // works, with less
	fail               // will not work
)

func (s status) mark() string { return [...]string{"✓", "!", "✗"}[s] }

// finding is the result of one check.
type finding struct {
	status status
	what   string // what was found
	fix    string // what to do, if anything
}

// doctorEnv is what the checks look at; tests replace it.
type doctorEnv struct {
	goos      string
	getenv    func(string) string
	goVersion func() (string, error) // "go1.27.2"
	readFile  func(string) ([]byte, error)
	stat      func(string) error
	dial      func(network, addr string) error
	busNames  func() (map[string]bool, error) // owned and activatable names of the session bus
	family    func(r rune) (string, bool)     // the system font that draws r
}

func systemDoctorEnv() doctorEnv {
	var fonts *text.Fonts
	return doctorEnv{
		goos:   runtime.GOOS,
		getenv: os.Getenv,
		goVersion: func() (string, error) {
			out, err := exec.Command("go", "env", "GOVERSION").Output()
			return strings.TrimSpace(string(out)), err
		},
		readFile: os.ReadFile,
		stat:     func(p string) error { _, err := os.Stat(p); return err },
		dial: func(network, addr string) error {
			c, err := net.Dial(network, addr)
			if err == nil {
				_ = c.Close()
			}
			return err
		},
		busNames: func() (map[string]bool, error) {
			conn, err := dbus.ConnectSessionBus()
			if err != nil {
				return nil, err
			}
			defer conn.Close()
			names := map[string]bool{}
			for _, m := range []string{"ListNames", "ListActivatableNames"} {
				var ns []string
				if err := conn.BusObject().Call("org.freedesktop.DBus."+m, 0).Store(&ns); err == nil {
					for _, n := range ns {
						names[n] = true
					}
				}
			}
			return names, nil
		},
		family: func(r rune) (string, bool) {
			if fonts == nil {
				fonts = text.NewFonts()
				if fonts.AddSystem() != nil {
					return "", false
				}
			}
			return fonts.FamilyFor(r)
		},
	}
}

const doctorUsage = `Usage: mago doctor

Checks what Mago applications need on this computer, and in the project
of the current folder, and says how to fix what is missing.
`

func cmdDoctor(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprint(stderr, doctorUsage)
		if args[0] == "-h" || args[0] == "-help" || args[0] == "--help" {
			return 0
		}
		return 2
	}
	return doctor(systemDoctorEnv(), stdout)
}

// doctor runs the checks and prints them; it returns 1 if one failed.
func doctor(e doctorEnv, out io.Writer) int {
	var fs []finding
	fs = append(fs, checkGo(e))
	fs = append(fs, checkProject(e)...)
	if e.goos == "linux" || strings.HasSuffix(e.goos, "bsd") {
		fs = append(fs, checkSession(e))
		fs = append(fs, checkBus(e)...)
	}
	fs = append(fs, checkFonts(e)...)
	code := 0
	for _, f := range fs {
		fmt.Fprintf(out, "%s %s\n", f.status.mark(), f.what)
		if f.fix != "" {
			for line := range strings.SplitSeq(f.fix, "\n") {
				fmt.Fprintf(out, "    %s\n", line)
			}
		}
		if f.status == fail {
			code = 1
		}
	}
	return code
}

// versionAtLeast compares Go versions such as "1.27.2" and "1.27".
func versionAtLeast(v, least string) bool {
	parse := func(s string) [3]int {
		var n [3]int
		for i, p := range strings.SplitN(s, ".", 3) {
			p = strings.TrimLeftFunc(p, func(r rune) bool { return r < '0' || r > '9' })
			end := strings.IndexFunc(p, func(r rune) bool { return r < '0' || r > '9' })
			if end >= 0 {
				p = p[:end]
			}
			n[i], _ = strconv.Atoi(p)
		}
		return n
	}
	a, b := parse(v), parse(least)
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return true
}

func checkGo(e doctorEnv) finding {
	v, err := e.goVersion()
	if err != nil || !strings.HasPrefix(v, "go") {
		return finding{fail, "Go is not installed, or not in PATH", "Install Go " + minGo + " or newer from https://go.dev/dl/"}
	}
	if !versionAtLeast(strings.TrimPrefix(v, "go"), minGo) {
		return finding{fail, fmt.Sprintf("Go %s is older than Mago needs (%s)", strings.TrimPrefix(v, "go"), minGo),
			"Install a newer Go from https://go.dev/dl/, or run go get toolchain@go" + minGo}
	}
	return finding{ok, "Go " + strings.TrimPrefix(v, "go") + ", no C compiler needed", ""}
}

// checkProject looks at the module of the current folder and its
// mago.yaml; nothing if the folder holds no module.
func checkProject(e doctorEnv) []finding {
	mod, err := e.readFile("go.mod")
	if err != nil {
		return nil
	}
	module := "this module"
	for line := range strings.SplitSeq(string(mod), "\n") {
		if m, found := strings.CutPrefix(strings.TrimSpace(line), "module "); found {
			module = strings.TrimSpace(m)
		}
	}
	var fs []finding
	if module == "github.com/mago-ui/mago" {
		return []finding{{ok, "This is Mago itself: run mago doctor in a program's folder to check its project", ""}}
	}
	if !bytes.Contains(mod, []byte("github.com/mago-ui/mago")) {
		fs = append(fs, finding{warn, module + " does not use Mago", "Make a project with mago new, or go get github.com/mago-ui/mago"})
		return fs
	}
	fs = append(fs, finding{ok, module + " uses Mago", ""})
	y, err := e.readFile("mago.yaml")
	if err != nil {
		return append(fs, finding{warn, "No mago.yaml: mago build uses a name and id of its own and no icon",
			"Add mago.yaml with name, id, icon and version, as mago new writes it"})
	}
	a, _ := parseAppInfo(bytes.NewReader(y))
	var missing []string
	for _, f := range []struct{ k, v string }{{"name", a.Name}, {"id", a.ID}, {"icon", a.Icon}, {"version", a.Version}} {
		if f.v == "" {
			missing = append(missing, f.k)
		}
	}
	switch {
	case len(missing) > 0:
		fs = append(fs, finding{warn, "mago.yaml lacks " + strings.Join(missing, ", "), "mago build uses defaults for them"})
	case strings.Count(a.ID, ".") < 2:
		fs = append(fs, finding{warn, "The id " + a.ID + " is not a reverse domain name", "Use one such as com.example.notes: Linux and macOS name the application by it"})
	default:
		fs = append(fs, finding{ok, fmt.Sprintf("mago.yaml: %s (%s) %s", a.Name, a.ID, a.Version), ""})
	}
	if a.Icon != "" {
		if e.stat(a.Icon) != nil {
			fs = append(fs, finding{fail, "The icon " + a.Icon + " of mago.yaml is missing", "Put a square PNG of 256 px or more there"})
		}
	}
	return fs
}

// checkSession finds the windowing system of a Linux session.
func checkSession(e doctorEnv) finding {
	force := e.getenv("MAGO_PLATFORM")
	if wl := e.getenv("WAYLAND_DISPLAY"); wl != "" && force != "x11" {
		path := wl
		if !pathpkg.IsAbs(path) {
			path = pathpkg.Join(e.getenv("XDG_RUNTIME_DIR"), wl)
		}
		if e.stat(path) != nil {
			return finding{fail, "WAYLAND_DISPLAY is " + wl + ", but its socket is missing", "Run the program inside the graphical session"}
		}
		return finding{ok, "Wayland session (" + wl + "): windows open through Wayland", ""}
	}
	if d := e.getenv("DISPLAY"); d != "" {
		host, rest, _ := strings.Cut(d, ":")
		num, _, _ := strings.Cut(rest, ".")
		if host == "" || host == "unix" {
			if e.dial("unix", "/tmp/.X11-unix/X"+num) != nil && e.dial("unix", "@/tmp/.X11-unix/X"+num) != nil {
				return finding{fail, "DISPLAY is " + d + ", but no X server answers there", "Run the program inside the graphical session"}
			}
		}
		return finding{ok, "X11 session (" + d + "): windows open through X11", ""}
	}
	return finding{fail, "No graphical session: neither WAYLAND_DISPLAY nor DISPLAY is set",
		"Run the program inside a Wayland or X11 session; tests run without one on the headless driver"}
}

// checkBus looks for the desktop services of the session bus.
func checkBus(e doctorEnv) []finding {
	names, err := e.busNames()
	if err != nil {
		return []finding{{warn, "No session D-Bus: system settings, file dialogs, the input method and the secret store are unavailable",
			"Run the program inside the desktop session (DBUS_SESSION_BUS_ADDRESS)"}}
	}
	var fs []finding
	if names["org.freedesktop.portal.Desktop"] {
		fs = append(fs, finding{ok, "xdg-desktop-portal: system theme, accent color, file dialogs, opening links", ""})
	} else {
		fs = append(fs, finding{warn, "No xdg-desktop-portal: the dark theme and accent color are not followed, file dialogs are unavailable",
			"Install xdg-desktop-portal and the one of your desktop (xdg-desktop-portal-kde, -gnome or -gtk)"})
	}
	switch {
	case names["org.fcitx.Fcitx5"]:
		fs = append(fs, finding{ok, "Input method: Fcitx 5 (Chinese, Japanese, Korean input)", ""})
	case names["org.freedesktop.IBus"] || e.getenv("IBUS_ADDRESS") != "":
		fs = append(fs, finding{ok, "Input method: IBus (Chinese, Japanese, Korean input)", ""})
	default:
		fs = append(fs, finding{warn, "No input method (Fcitx 5 or IBus): only the keyboard layouts type",
			"For Chinese and Japanese, install fcitx5 with fcitx5-chinese-addons and fcitx5-mozc, or ibus with its engines"})
	}
	if names["org.freedesktop.secrets"] {
		fs = append(fs, finding{ok, "Secret store (Secret Service)", ""})
	} else {
		fs = append(fs, finding{warn, "No secret store: the secret package reports it unavailable",
			"Install gnome-keyring or KWallet"})
	}
	return fs
}

// checkFonts checks that the system has fonts for the scripts most text
// uses.
func checkFonts(e doctorEnv) []finding {
	f, has := e.family('A')
	if !has {
		return []finding{{fail, "No system fonts: text cannot be drawn",
			"Install fonts, such as Noto (fonts-noto, noto-fonts or google-noto-sans-fonts)"}}
	}
	fs := []finding{{ok, "Fonts: " + f + " for Latin text", ""}}
	for _, c := range []struct {
		r    rune
		what string
		pkg  string
	}{
		{'Ж', "Cyrillic", "a font with Cyrillic, such as Noto Sans"},
		{'中', "Chinese and Japanese", "Noto Sans CJK (fonts-noto-cjk, noto-fonts-cjk or google-noto-sans-cjk-fonts)"},
		{'😀', "emoji", "Noto Color Emoji (fonts-noto-color-emoji or noto-fonts-emoji)"},
	} {
		if _, has := e.family(c.r); !has {
			fs = append(fs, finding{warn, "No font for " + c.what + ": it shows as boxes", "Install " + c.pkg})
		}
	}
	return fs
}
