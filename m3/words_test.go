package m3_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// Words lists exactly the labels that the components pass to word, and
// those of ui's standard commands.
func TestWordsListed(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	var used []string
	fs := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := c.Fun.(*ast.Ident); !ok || id.Name != "word" || len(c.Args) != 4 {
				return true
			}
			lit, ok := c.Args[2].(*ast.BasicLit)
			if !ok {
				t.Errorf("%v: word with an English label that is not a literal", fs.Position(c.Pos()))
				return true
			}
			s, _ := strconv.Unquote(lit.Value)
			used = append(used, s)
			return true
		})
	}
	if len(used) == 0 {
		t.Fatal("found no calls of word")
	}
	words := m3.Words()
	for _, u := range used {
		if !slices.Contains(words, u) {
			t.Errorf("%q is used but Words does not list it", u)
		}
	}
	for _, w := range words {
		if !slices.Contains(used, w) && !slices.Contains(ui.Words(), w) {
			t.Errorf("Words lists %q, which no component uses", w)
		}
	}
	if !slices.IsSorted(words) || !slices.Contains(words, "Select All") {
		t.Errorf("Words: %q", words)
	}
}

// A Translator gives the labels of components and of standard commands;
// what it leaves out stays English, and labels the application gave stay
// as given.
func TestTranslator(t *testing.T) {
	de := map[string]string{"Cut": "Ausschneiden", "Copy": "Kopieren", "Show password": "Passwort zeigen"}
	var pass, name string
	w := magotest.New(t, page(func() ui.Node {
		return ui.Provide(ui.Translator(func(en string) string { return de[en] }), ui.Column(
			m3.TextField{Label: "Name", Value: &name},
			m3.TextField{Label: "Password", Value: &pass, Input: ui.InputPassword},
			m3.TextField{Label: "PIN", Value: &pass, Input: ui.InputPassword, RevealLabel: "PIN zeigen"},
		))
	}), magotest.Options{Width: 500, Height: 500})
	if w.Find(ui.RoleButton, "Passwort zeigen") == nil || w.Find(ui.RoleButton, "PIN zeigen") == nil {
		t.Errorf("the reveal buttons:\n%s", w.Semantics())
	}
	name = "x"
	w.Invalidate()
	w.Settle()
	b := w.Get(ui.RoleTextField, "Name").Bounds
	w.ClickAt(paint.Pt((b.X0+b.X1)/2, (b.Y0+b.Y1)/2), ui.ButtonRight)
	w.Settle()
	for _, l := range []string{"Ausschneiden Ctrl+X", "Kopieren Ctrl+C", "Paste Ctrl+V", "Select All Ctrl+A"} {
		if w.Find(ui.RoleMenuItem, l) == nil {
			t.Errorf("no %q in the field's menu:\n%s", l, w.Semantics())
		}
	}
}
