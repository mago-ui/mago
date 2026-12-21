package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewProject(t *testing.T) {
	p, err := newProject("github.com/me/note-pad", "", "")
	if err != nil || p.Name != "note-pad" || p.Title != "Note pad" || p.ID != "com.example.note_pad" {
		t.Errorf("%+v %v", p, err)
	}
	p, err = newProject("atlas", "dev.atlas.Atlas", "Atlas")
	if err != nil || p.Module != "atlas" || p.ID != "dev.atlas.Atlas" || p.Title != "Atlas" {
		t.Errorf("%+v %v", p, err)
	}
	for _, bad := range []string{"", "/abs", "./rel", "my app", `a\b`, "github.com/me/a.b"} {
		if _, err := newProject(bad, "", ""); err == nil {
			t.Errorf("%q taken as a module path", bad)
		}
	}
	if _, err := newProject("x", "", `say "hi"`); err == nil {
		t.Error("a title with quotes taken")
	}
}

// downloadModules fills the module cache with all that go mod tidy looks
// at, the tests of Mago's dependencies too, so that the project is then
// made offline. It works on a copy: the command may add to go.sum.
func downloadModules(t *testing.T, repo string) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(repo, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "mod", "download", "all")
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go mod download: %v\n%s", err, b)
	}
}

// TestNew makes a project from the checkout, offline, and vets, tests
// and builds it as its user would.
func TestNew(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a project")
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
	if code := run([]string{"new", "-mago", repo, "example.org/hello"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "cd hello") {
		t.Errorf("no next steps:\n%s", out.String())
	}
	for _, f := range []string{"main.go", "main_test.go", "go.mod", "go.sum", "mago.yaml", "icon.png", ".gitignore"} {
		if _, err := os.Stat(filepath.Join("hello", f)); err != nil {
			t.Error(err)
		}
	}
	for _, args := range [][]string{{"gofmt", "-l", "."}, {"go", "vet", "./..."}, {"go", "test", "./..."}} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = "hello"
		b, err := cmd.CombinedOutput()
		if err != nil || (args[0] == "gofmt" && len(b) > 0) {
			t.Errorf("%s: %v\n%s", strings.Join(args, " "), err, b)
		}
	}
	if code := run([]string{"new", "-mago", repo, "example.org/hello"}, &out, &errOut); code == 0 {
		t.Error("new wrote over an existing folder")
	}
}
