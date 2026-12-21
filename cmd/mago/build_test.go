package main

import (
	"bytes"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// peResources walks the resource tree of an executable: data by type and
// id (the first language).
func peResources(t *testing.T, path string) map[[2]uint32][]byte {
	t.Helper()
	f, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := f.Section(".rsrc")
	if s == nil {
		t.Fatal("no .rsrc section")
	}
	data, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	entries := func(at uint32) [][2]uint32 {
		n := uint32(le.Uint16(data[at+12:])) + uint32(le.Uint16(data[at+14:]))
		var out [][2]uint32
		for i := range n {
			e := at + 16 + 8*i
			out = append(out, [2]uint32{le.Uint32(data[e:]), le.Uint32(data[e+4:])})
		}
		return out
	}
	res := map[[2]uint32][]byte{}
	for _, typ := range entries(0) {
		for _, id := range entries(typ[1] &^ (1 << 31)) {
			lang := entries(id[1] &^ (1 << 31))[0]
			de := lang[1]
			rva, size := le.Uint32(data[de:]), le.Uint32(data[de+4:])
			off := rva - s.VirtualAddress
			res[[2]uint32{typ[0], id[0]}] = data[off : off+size]
		}
	}
	return res
}

// TestBuild builds a project of mago new for Linux, Windows and macOS
// and looks into what it made.
func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds programs")
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	downloadModules(t, repo)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	if code := run([]string{"new", "-mago", repo, "-id", "org.example.hello", "example.org/hello"}, &out, &errOut); code != 0 {
		t.Fatalf("new: %s%s", out.String(), errOut.String())
	}
	t.Chdir("hello")
	out.Reset()
	for _, args := range [][]string{{"-os", "linux", "-arch", "amd64"}, {"-os", "windows", "-arch", "amd64,arm64"}, {"-os", "darwin", "-arch", "arm64"}} {
		if code := run(append([]string{"build"}, args...), &out, &errOut); code != 0 {
			t.Fatalf("build %v exit %d: %s%s", args, code, out.String(), errOut.String())
		}
	}
	if matches, _ := filepath.Glob("*.syso"); len(matches) != 0 {
		t.Errorf("left behind: %v", matches)
	}

	// Linux: the program, its desktop entry and icon.
	desktop, err := os.ReadFile("dist/linux-amd64/org.example.hello.desktop")
	if err != nil || !strings.Contains(string(desktop), "Name=Hello\n") || !strings.Contains(string(desktop), "Icon=org.example.hello\n") {
		t.Errorf("desktop entry %q (%v)", desktop, err)
	}
	for _, f := range []string{"dist/linux-amd64/hello", "dist/linux-amd64/org.example.hello.png"} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}

	// Windows: the icon in six sizes and the manifest, in each
	// architecture's executable, which is a GUI program.
	for _, arch := range []string{"amd64", "arm64"} {
		exe := "dist/windows-" + arch + "/hello.exe"
		res := peResources(t, exe)
		group := res[[2]uint32{rtGroupIcon, 1}]
		if len(group) != 6+14*len(iconSizes) || binary.LittleEndian.Uint16(group[4:]) != uint16(len(iconSizes)) {
			t.Errorf("%s: group icon %d bytes", arch, len(group))
		}
		if big := res[[2]uint32{rtIcon, uint32(len(iconSizes))}]; !bytes.HasPrefix(big, []byte("\x89PNG")) {
			t.Errorf("%s: the 256 icon is not PNG", arch)
		}
		if small := res[[2]uint32{rtIcon, 1}]; len(small) != 40+16*16*4+16*4 {
			t.Errorf("%s: the 16 icon is %d bytes", arch, len(small))
		}
		if m := string(res[[2]uint32{rtManifest, 1}]); !strings.Contains(m, "PerMonitorV2") || !strings.Contains(m, `version="0.1.0.0"`) {
			t.Errorf("%s: manifest %q", arch, m)
		}
		f, err := pe.Open(exe)
		if err != nil {
			t.Fatal(err)
		}
		var sub uint16
		switch h := f.OptionalHeader.(type) {
		case *pe.OptionalHeader64:
			sub = h.Subsystem
		case *pe.OptionalHeader32:
			sub = h.Subsystem
		}
		_ = f.Close()
		if sub != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
			t.Errorf("%s: subsystem %d, not a GUI program", arch, sub)
		}
	}

	// macOS: the bundle.
	app := "dist/darwin-arm64/Hello.app/Contents/"
	plist, err := os.ReadFile(app + "Info.plist")
	if err != nil || !strings.Contains(string(plist), "<string>org.example.hello</string>") || !strings.Contains(string(plist), "<string>hello</string>") {
		t.Errorf("Info.plist %s (%v)", plist, err)
	}
	icns, err := os.ReadFile(app + "Resources/icon.icns")
	if err != nil || string(icns[:4]) != "icns" || int(binary.BigEndian.Uint32(icns[4:])) != len(icns) {
		t.Errorf("icns %d bytes (%v)", len(icns), err)
	}
	if f, err := macho.Open(app + "MacOS/hello"); err != nil || f.Cpu != macho.CpuArm64 {
		t.Errorf("the program: %v", err)
	} else {
		if got := minOS(f); got != minMacOS || !strings.Contains(string(plist), "<string>"+got+"</string>") {
			t.Errorf("the program needs macOS %s, Info.plist says %s", got, minMacOS)
		}
		_ = f.Close()
	}
}

// minOS reads the oldest macOS a program runs on from its
// LC_BUILD_VERSION: the command, its size, the platform, then the
// version as xxxx.yy.zz.
func minOS(f *macho.File) string {
	for _, l := range f.Loads {
		if b := l.Raw(); len(b) >= 16 && f.ByteOrder.Uint32(b) == 0x32 {
			v := f.ByteOrder.Uint32(b[12:])
			return fmt.Sprintf("%d.%d", v>>16, v>>8&0xff)
		}
	}
	return ""
}
