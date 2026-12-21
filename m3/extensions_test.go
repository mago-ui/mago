package m3_test

import (
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestExtensionsListed keeps the package documentation's list of
// extensions over M3 the same as the types and fields whose comments
// say "Extension:".
func TestExtensionsListed(t *testing.T) {
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, n := range names {
		if strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	p, err := doc.NewFromFiles(fset, files, "github.com/mago-ui/mago/m3")
	if err != nil {
		t.Fatal(err)
	}
	var marked []string
	for _, ty := range p.Types {
		if strings.Contains(ty.Doc, "Extension:") {
			marked = append(marked, ty.Name)
		}
		st, ok := ty.Decl.Specs[0].(*ast.TypeSpec).Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, f := range st.Fields.List {
			if f.Doc != nil && strings.Contains(f.Doc.Text(), "Extension:") {
				for _, n := range f.Names {
					marked = append(marked, ty.Name+"."+n.Name)
				}
			}
		}
	}
	i := strings.Index(p.Doc, "# Extensions")
	if i < 0 {
		t.Fatal("the package documentation has no Extensions section")
	}
	listed := regexp.MustCompile(`\b[A-Z]\w*(\.[A-Z]\w*)?\b`).FindAllString(p.Doc[i:], -1)
	for _, m := range marked {
		if !slices.Contains(listed, m) {
			t.Errorf("%s says Extension: but the package documentation does not list it", m)
		}
	}
	for _, l := range listed {
		known := slices.ContainsFunc(p.Types, func(ty *doc.Type) bool { return ty.Name == strings.Split(l, ".")[0] })
		if known && !slices.Contains(marked, l) {
			t.Errorf("the package documentation lists %s, whose comment does not say Extension:", l)
		}
	}
	if len(marked) < 20 {
		t.Errorf("only %d extensions marked: %v", len(marked), marked)
	}
}
