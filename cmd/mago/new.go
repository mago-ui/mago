package main

import (
	"bytes"
	"embed"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/paint"
)

//go:embed template/*.tmpl
var templates embed.FS

// project is what the templates fill in.
type project struct {
	Module string // github.com/me/notes
	Name   string // notes: the folder and the binary
	Title  string // Notes
	ID     string // com.example.notes
}

const newUsage = `Usage: mago new [flags] <module>

Creates a Mago application in a new folder named after the last element
of the module path: mago new github.com/me/notes makes ./notes.

Flags:
  -id string     application id, reverse domain name (default com.example.<name>)
  -title string  window title (default the name, capitalized)
  -mago dir      use the Mago checkout in dir instead of a released version
`

func cmdNew(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	id := fs.String("id", "", "")
	title := fs.String("title", "", "")
	local := fs.String("mago", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		if err != nil && !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(stderr, "mago new: %v\n\n", err)
		}
		fmt.Fprint(stderr, newUsage)
		return 2
	}
	p, err := newProject(fs.Arg(0), *id, *title)
	if err != nil {
		fmt.Fprintf(stderr, "mago new: %v\n", err)
		return 2
	}
	if err := create(p, *local, stdout); err != nil {
		fmt.Fprintf(stderr, "mago new: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "\nCreated %s. Next:\n\n  cd %s\n  mago run      # restarts as you edit\n  go test ./...\n", p.Name, p.Name)
	return 0
}

// newProject checks the module path and derives the rest.
func newProject(module, id, title string) (project, error) {
	module = strings.TrimSuffix(module, "/")
	if module == "" || strings.ContainsAny(module, " \\:") || strings.HasPrefix(module, "/") || strings.HasPrefix(module, ".") {
		return project{}, fmt.Errorf("%q is not a module path, such as notes or github.com/me/notes", module)
	}
	name := path.Base(module)
	if name == "" || name == "." || !validName(name) {
		return project{}, fmt.Errorf("%q does not end in a name of letters, digits, - and _", module)
	}
	if id == "" {
		id = "com.example." + strings.Map(func(r rune) rune {
			if r == '-' {
				return '_'
			}
			return unicode.ToLower(r)
		}, name)
	}
	if title == "" {
		r := []rune(strings.NewReplacer("-", " ", "_", " ").Replace(name))
		r[0] = unicode.ToUpper(r[0])
		title = string(r)
	}
	if strings.ContainsAny(title, "\"\\\n") || strings.ContainsAny(id, "\"\\\n ") {
		return project{}, errors.New("the title and id must not hold quotes, backslashes or line breaks")
	}
	return project{Module: module, Name: name, Title: title, ID: id}, nil
}

func validName(s string) bool {
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// create writes the project into ./Name and fetches its modules.
func create(p project, local string, stdout io.Writer) error {
	dir := p.Name
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists", dir)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	files := map[string]string{
		"main.go.tmpl":      "main.go",
		"main_test.go.tmpl": "main_test.go",
		"mago.yaml.tmpl":    "mago.yaml",
		"gitignore.tmpl":    ".gitignore",
	}
	for src, dst := range files {
		t, err := template.ParseFS(templates, "template/"+src)
		if err != nil {
			return err
		}
		var b bytes.Buffer
		if err := t.Execute(&b, p); err != nil {
			return err
		}
		out := b.Bytes()
		if strings.HasSuffix(dst, ".go") {
			if out, err = format.Source(out); err != nil {
				return fmt.Errorf("%s: %w", dst, err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, dst), out, 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "icon.png"), icon(), 0o644); err != nil {
		return err
	}

	gomod := fmt.Sprintf("module %s\n\ngo %s\n", p.Module, goVersion())
	if local != "" {
		abs, err := filepath.Abs(local)
		if err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(abs, "magotest")); err != nil {
			return fmt.Errorf("%s is not a Mago checkout", local)
		}
		gomod += fmt.Sprintf("\nrequire github.com/mago-ui/mago v0.0.0\n\nreplace github.com/mago-ui/mago => %s\n", filepath.ToSlash(abs))
		// Mago's go.sum vouches for its own modules: no checksum
		// database needed.
		if sum, err := os.ReadFile(filepath.Join(abs, "go.sum")); err == nil {
			if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
				return err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		return err
	}
	if local == "" {
		v := version()
		if v == "(devel)" {
			v = "latest"
		}
		if err := goCmd(dir, stdout, "get", "github.com/mago-ui/mago@"+v); err != nil {
			return fmt.Errorf("go get: %w (the project is written; run go mod tidy in it when online)", err)
		}
	}
	if err := goCmd(dir, stdout, "mod", "tidy"); err != nil {
		return fmt.Errorf("go mod tidy: %w", err)
	}
	return nil
}

// goVersion is the go line of a new go.mod: the language version of
// the Go that runs, which Mago's own go.mod does not exceed.
func goVersion() string {
	out, err := exec.Command("go", "env", "GOVERSION").Output()
	v := strings.TrimPrefix(strings.TrimSpace(string(out)), "go")
	if err != nil || v == "" {
		return "1.27"
	}
	// go1.27.2 → 1.27, go1.28rc1 → 1.28.
	major, rest, _ := strings.Cut(v, ".")
	i := strings.IndexFunc(rest, func(r rune) bool { return !unicode.IsDigit(r) })
	if i >= 0 {
		rest = rest[:i]
	}
	if rest == "" {
		return "1.27"
	}
	return major + "." + rest
}

func goCmd(dir string, out io.Writer, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, out, out
	return cmd.Run()
}

// icon draws the project's starting icon, 256 px: a rounded square in
// M3's baseline primary with a white M.
func icon() []byte {
	const s = 256
	var l paint.List
	l.FillRRect(paint.RoundRect(paint.XYWH(16, 16, s-32, s-32), 56), paint.Solid(paint.Hex(0x6750A4)))
	var m paint.Path
	m.MoveTo(76, 180).LineTo(76, 80).LineTo(128, 140).LineTo(180, 80).LineTo(180, 180)
	l.Stroke(&m, paint.Stroke{Width: 22, Cap: paint.RoundCap, Join: paint.RoundJoin}, paint.Solid(paint.Hex(0xFFFFFF)))
	tg := soft.NewTarget(s, s)
	var r soft.Renderer
	r.Render(tg, &l, []image.Rectangle{image.Rect(0, 0, s, s)})
	img := image.NewNRGBA(image.Rect(0, 0, s, s))
	for i := 0; i < len(tg.Pix); i += 4 { // premultiplied BGRA → straight RGBA
		a := tg.Pix[i+3]
		if a == 0 {
			continue
		}
		un := func(c uint8) uint8 { return uint8(min(int(c)*255/int(a), 255)) }
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = un(tg.Pix[i+2]), un(tg.Pix[i+1]), un(tg.Pix[i]), a
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
