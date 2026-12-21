package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"html"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/image/draw"
)

const buildUsage = `Usage: mago build [flags] [package]

Builds the package (the current folder by default) for each system and
architecture asked, without cgo, and packages it with the name, id,
icon and version of mago.yaml:

  linux    the program, <id>.desktop and <id>.png
  windows  the .exe with its icon and manifest, without a console
  darwin   <Name>.app with Info.plist and the icon

Flags:
  -os list     systems, comma-separated: linux, windows, darwin (default this one)
  -arch list   architectures: amd64, arm64, 386 (default this one)
  -o dir       where the builds go, one folder each (default dist)
`

// minMacOS is the oldest macOS the programs run on: the one Go's linker
// builds for. A test compares it with a built program.
const minMacOS = "13.0"

// appInfo is what mago.yaml says.
type appInfo struct {
	Name, ID, Icon, Version string
}

// readAppInfo reads mago.yaml.
func readAppInfo(path string) (appInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return appInfo{}, err
	}
	defer f.Close()
	return parseAppInfo(f)
}

// parseAppInfo reads the flat "key: value" lines of mago.yaml.
func parseAppInfo(r io.Reader) (appInfo, error) {
	var a appInfo
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "name":
			a.Name = v
		case "id":
			a.ID = v
		case "icon":
			a.Icon = v
		case "version":
			a.Version = v
		}
	}
	return a, sc.Err()
}

func cmdBuild(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("build", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	oses := fl.String("os", runtime.GOOS, "")
	arches := fl.String("arch", runtime.GOARCH, "")
	out := fl.String("o", "dist", "")
	if err := fl.Parse(args); err != nil || fl.NArg() > 1 {
		fmt.Fprint(stderr, buildUsage)
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	pkg := "."
	if fl.NArg() == 1 {
		pkg = fl.Arg(0)
	}
	b, err := newBuilder(pkg, *out)
	if err != nil {
		fmt.Fprintf(stderr, "mago build: %v\n", err)
		return 1
	}
	for _, goos := range strings.Split(*oses, ",") {
		for _, arch := range strings.Split(*arches, ",") {
			goos, arch := strings.TrimSpace(goos), strings.TrimSpace(arch)
			dir, err := b.build(goos, arch)
			if err != nil {
				fmt.Fprintf(stderr, "mago build: %s/%s: %v\n", goos, arch, err)
				return 1
			}
			fmt.Fprintf(stdout, "%s/%s: %s\n", goos, arch, dir)
		}
	}
	return 0
}

// builder builds one package.
type builder struct {
	pkg, dir string // the package, and its folder
	bin      string // the program's file name
	out      string
	info     appInfo
	icon     image.Image // nil if none
}

func newBuilder(pkg, out string) (*builder, error) {
	o, err := exec.Command("go", "list", "-f", "{{.Dir}}\n{{.Name}}\n{{.Module.Dir}}", pkg).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("go list %s: %s", pkg, bytes.TrimSpace(ee.Stderr))
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(o)), "\n")
	if len(lines) < 2 || lines[1] != "main" {
		return nil, fmt.Errorf("%s is not a program (package main)", pkg)
	}
	b := &builder{pkg: pkg, dir: lines[0], bin: filepath.Base(lines[0]), out: out}
	// mago.yaml next to the program, or at the module's root.
	for _, d := range []string{b.dir, lines[len(lines)-1]} {
		if a, err := readAppInfo(filepath.Join(d, "mago.yaml")); err == nil {
			b.info = a
			if a.Icon != "" && !filepath.IsAbs(a.Icon) {
				b.info.Icon = filepath.Join(d, a.Icon)
			}
			break
		}
	}
	if b.info.Name == "" {
		b.info.Name = titleOf(b.bin)
	}
	if b.info.ID == "" {
		b.info.ID = "com.example." + b.bin
	}
	if b.info.Version == "" {
		b.info.Version = "0.1.0"
	}
	if b.info.Icon != "" {
		f, err := os.Open(b.info.Icon)
		if err != nil {
			return nil, fmt.Errorf("the icon: %w", err)
		}
		defer f.Close()
		if b.icon, err = png.Decode(f); err != nil {
			return nil, fmt.Errorf("the icon %s: %w", b.info.Icon, err)
		}
	}
	return b, nil
}

func titleOf(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// gobuild builds the program into file.
func (b *builder) gobuild(goos, arch, file string, ldflags string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", ldflags, "-o", file, b.pkg)
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=0")
	var o bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &o
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build: %w\n%s", err, o.String())
	}
	return nil
}

// build builds and packages for one system and architecture; it returns
// the folder.
func (b *builder) build(goos, arch string) (string, error) {
	dir := filepath.Join(b.out, goos+"-"+arch)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	switch goos {
	case "linux", "freebsd", "openbsd", "netbsd":
		return dir, b.linux(dir, goos, arch)
	case "windows":
		return dir, b.windows(dir, arch)
	case "darwin":
		return dir, b.darwin(dir, arch)
	}
	return "", fmt.Errorf("unknown system %q", goos)
}

func (b *builder) linux(dir, goos, arch string) error {
	if err := b.gobuild(goos, arch, filepath.Join(dir, b.bin), "-s -w"); err != nil {
		return err
	}
	desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nExec=%s\nIcon=%s\nTerminal=false\nCategories=Utility;\nStartupWMClass=%s\n",
		b.info.Name, b.bin, b.info.ID, b.info.ID)
	if err := os.WriteFile(filepath.Join(dir, b.info.ID+".desktop"), []byte(desktop), 0o644); err != nil {
		return err
	}
	if b.icon == nil {
		return nil
	}
	return writePNG(filepath.Join(dir, b.info.ID+".png"), scaled(b.icon, 256))
}

func (b *builder) windows(dir, arch string) error {
	if b.icon != nil {
		res, err := winResources(b.icon, b.info.ID, b.info.Version)
		if err != nil {
			return err
		}
		obj, err := syso(res, arch)
		if err != nil {
			return err
		}
		// go build links the .syso files of the package's folder; the
		// name keeps it to this system and architecture.
		path := filepath.Join(b.dir, fmt.Sprintf("zz_mago_resources_windows_%s.syso", arch))
		if err := os.WriteFile(path, obj, 0o644); err != nil {
			return err
		}
		defer os.Remove(path)
	}
	return b.gobuild("windows", arch, filepath.Join(dir, b.bin+".exe"), "-s -w -H windowsgui")
}

func (b *builder) darwin(dir, arch string) error {
	app := filepath.Join(dir, b.info.Name+".app", "Contents")
	for _, d := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(app, d), 0o755); err != nil {
			return err
		}
	}
	if err := b.gobuild("darwin", arch, filepath.Join(app, "MacOS", b.bin), "-s -w"); err != nil {
		return err
	}
	esc := html.EscapeString
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>` + esc(b.info.Name) + `</string>
	<key>CFBundleDisplayName</key><string>` + esc(b.info.Name) + `</string>
	<key>CFBundleIdentifier</key><string>` + esc(b.info.ID) + `</string>
	<key>CFBundleExecutable</key><string>` + esc(b.bin) + `</string>
	<key>CFBundleIconFile</key><string>icon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>` + esc(b.info.Version) + `</string>
	<key>CFBundleVersion</key><string>` + esc(b.info.Version) + `</string>
	<key>LSMinimumSystemVersion</key><string>` + minMacOS + `</string>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
`
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}
	if b.icon == nil {
		return nil
	}
	icns, err := makeICNS(b.icon)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(app, "Resources", "icon.icns"), icns, 0o644)
}

// scaled returns img at size×size.
func scaled(img image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}

func writePNG(path string, img image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// makeICNS makes a macOS icon: PNG images of 128 to 1024 pixels under
// their icns types.
func makeICNS(img image.Image) ([]byte, error) {
	var body bytes.Buffer
	for _, e := range []struct {
		typ  string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		var p bytes.Buffer
		if err := png.Encode(&p, scaled(img, e.size)); err != nil {
			return nil, err
		}
		body.WriteString(e.typ)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+p.Len()))
		body.Write(p.Bytes())
	}
	var b bytes.Buffer
	b.WriteString("icns")
	_ = binary.Write(&b, binary.BigEndian, uint32(8+body.Len()))
	b.Write(body.Bytes())
	return b.Bytes(), nil
}
