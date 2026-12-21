// Package docs_test keeps the documentation true: the programs in it
// build, and its tests pass.
package docs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPrograms builds every Go block that is a whole file, and runs the
// test among them, which is of the first program. The files are only an overlay on this module.
func TestPrograms(t *testing.T) {
	if testing.Short() {
		t.Skip("builds programs")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	overlay := map[string]string{}
	var pkgs []string
	for _, doc := range []string{"guide.md", "../README.md"} {
		b, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.ToLower(strings.TrimSuffix(filepath.Base(doc), ".md"))
		first := ""
		for i, m := range regexp.MustCompile("(?s)```go\r?\n(package main.*?)```").FindAllStringSubmatch(string(b), -1) {
			pkg, file := name+string(rune('a'+i)), "main.go"
			if strings.Contains(m[1], `"testing"`) {
				pkg, file = first, "main_test.go"
			} else {
				pkgs = append(pkgs, "./docs/"+pkg)
			}
			if first == "" {
				first = pkg
			}
			src := filepath.Join(tmp, pkg+file)
			if err := os.WriteFile(src, []byte(m[1]), 0o644); err != nil {
				t.Fatal(err)
			}
			overlay[filepath.Join(root, "docs", pkg, file)] = src
		}
	}
	if len(pkgs) < 6 {
		t.Fatalf("only %d programs found", len(pkgs))
	}
	j, err := json.Marshal(map[string]any{"Replace": overlay})
	if err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(list, j, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("%s %s: %v\n%s", name, args[0], err, out)
		}
		return string(out)
	}
	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	run("go", append([]string{"build", "-overlay", list, "-o", bin}, pkgs...)...)
	exe := filepath.Join(tmp, "guide.test.exe") // the suffix Windows asks for
	run("go", "test", "-c", "-vet=off", "-overlay", list, "-o", exe, pkgs[0])
	if out := run(exe, "-test.v"); !strings.Contains(out, "--- PASS: TestCounter") {
		t.Errorf("the guide's test did not run:\n%s", out)
	}
}
