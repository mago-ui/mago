package magotest_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

// form is a small application: a host name, a checkbox, Save and Ctrl+S,
// and a snackbar that says it saved.
type form struct {
	host    string
	keep    bool
	saved   []string
	snack   bool
	dark    bool
	updates int
}

func (f *form) save() { f.saved, f.snack = append(f.saved, f.host), true }

func (f *form) Build() ui.Node {
	th := theme.Default(f.dark)
	col := ui.Column(
		m3.TextField{Label: "Имя хоста", Value: &f.host, OnSubmit: f.save},
		m3.Checkbox{Label: "Запомнить", Checked: f.keep, OnChange: func(v bool) { f.keep = v }},
		m3.Button{Label: "Сохранить", OnClick: f.save},
		m3.Snackbar{Open: f.snack, Text: "Сохранено", Duration: 4 * time.Second, OnClose: func() { f.snack = false }},
	)
	col.Gap = 12
	return theme.Provide(th, ui.Shortcuts{
		Keys:  []ui.Shortcut{{Rune: 's', Key: key.S, Primary: true, Do: f.save}},
		Child: ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface, Padding: ui.All(16), Child: col},
	})
}

func TestForm(t *testing.T) {
	f := &form{}
	w := magotest.New(t, f, magotest.Options{Width: 360, Height: 320})

	w.Click(w.Get(ui.RoleTextField, "Имя хоста"))
	if n := w.Focused(); n == nil || n.Label != "Имя хоста" {
		t.Fatalf("focus after a click: %v", n)
	}
	w.Type("srv-01")
	w.Press(key.Enter)
	if len(f.saved) != 1 || f.saved[0] != "srv-01" {
		t.Fatalf("Enter saved %q", f.saved)
	}
	if w.FindText("Сохранено") == nil {
		t.Error("no snackbar")
	}
	// The snackbar goes after its 4 s; the clock moves only when told.
	w.Advance(2 * time.Second)
	if !f.snack {
		t.Error("the snackbar went early")
	}
	w.Advance(3 * time.Second)
	w.Settle()
	if f.snack || w.FindText("Сохранено") != nil {
		t.Error("the snackbar stayed")
	}

	w.Click(w.Get(ui.RoleCheckBox, "Запомнить"))
	if !f.keep || w.Get(ui.RoleCheckBox, "Запомнить").Checked != ui.Checked {
		t.Error("the checkbox did not check")
	}
	w.Activate(w.Get(ui.RoleButton, "Сохранить"))
	w.Press(key.S, key.ModCtrl)
	if len(f.saved) != 3 {
		t.Errorf("the button and Ctrl+S saved %q", f.saved)
	}
	w.Advance(5 * time.Second)
	w.Snapshot("form")
}

// TestSnapshotMismatch fails on a changed window and leaves what it drew
// beside the snapshot.
func TestSnapshotMismatch(t *testing.T) {
	if magotest.Updating() {
		t.Skip("updating snapshots")
	}
	dir := t.TempDir()
	light := magotest.New(t, &form{}, magotest.Options{Width: 200, Height: 120, Testdata: dir})
	t.Setenv("MAGOTEST_UPDATE", "1")
	light.Snapshot("x")
	t.Setenv("MAGOTEST_UPDATE", "")

	ft := &fakeT{TB: t}
	dark := magotest.New(ft, &form{dark: true}, magotest.Options{Width: 200, Height: 120, Testdata: dir})
	dark.Snapshot("x")
	if !ft.failed {
		t.Error("a dark window matched a light snapshot")
	}
	if _, err := os.Stat(filepath.Join(dir, "x.got.png")); err != nil {
		t.Errorf("no .got.png: %v", err)
	}
	ft.failed = false
	same := magotest.New(ft, &form{}, magotest.Options{Width: 200, Height: 120, Testdata: dir})
	same.Snapshot("x")
	if ft.failed {
		t.Error("the same window did not match")
	}
	if _, err := os.Stat(filepath.Join(dir, "x.got.png")); err == nil {
		t.Error("the .got.png stayed after a match")
	}
}

// fakeT records failures instead of failing the test.
type fakeT struct {
	testing.TB
	failed bool
}

func (f *fakeT) Errorf(string, ...any) { f.failed = true }
