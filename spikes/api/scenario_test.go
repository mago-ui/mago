package api_test

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	elmex "github.com/mago-ui/mago/spikes/api/elm/example"
	elmui "github.com/mago-ui/mago/spikes/api/elm/ui"
	rbex "github.com/mago-ui/mago/spikes/api/rebuild/example"
	rbui "github.com/mago-ui/mago/spikes/api/rebuild/ui"
	sigex "github.com/mago-ui/mago/spikes/api/signals/example"
	sigui "github.com/mago-ui/mago/spikes/api/signals/ui"
	"github.com/mago-ui/mago/spikes/api/tree"
)

var update = flag.Bool("update", false, "rewrite testdata/scenario.golden")

var variants = []struct {
	name  string
	mount func() tree.Host
}{
	{"A-signals", func() tree.Host { return sigui.Mount(sigex.App) }},
	{"B-rebuild", func() tree.Host { return rbui.Mount(rbex.NewApp()) }},
	{"C-elm", func() tree.Host { return elmui.Run(elmex.Program()) }},
}

// scenario plays one user session and returns tree snapshots after key steps.
func scenario(d *tree.Driver) string {
	var out strings.Builder
	snap := func(step string) {
		fmt.Fprintf(&out, "== %s\n%s\n", step, tree.Dump(d.Host.Root()))
	}

	snap("start")
	d.Type("Новая задача", "Купить молоко")
	d.Click("Добавить")
	d.Type("Новая задача", "Позвонить маме")
	d.Submit("Новая задача")
	snap("two tasks added")
	d.Toggle("Купить молоко")
	snap("first done")
	d.Select("Фильтр", "Активные")
	snap("filter active")
	d.Select("Фильтр", "Все")
	d.Click("Очистить готовые")
	d.Click("Удалить «Позвонить маме»")
	snap("list emptied")

	d.Select("Раздел", "Настройки")
	snap("settings")
	d.Type("Имя", "  ")
	snap("name invalid")
	d.Type("Имя", "Ада")
	d.Toggle("Уведомления на почту")
	snap("email required")
	d.Type("Email", "ada@example.com")
	d.Select("Тема", "Тёмная")
	d.Click("Сохранить")
	snap("saved")
	d.Slide("Размер шрифта", 16)
	d.Click("Сбросить")
	snap("reset")

	d.Select("Раздел", "Задачи")
	d.Type("Новая задача", "После вкладок")
	d.Click("Добавить")
	snap("back to tasks")
	return out.String()
}

func TestScenario(t *testing.T) {
	const golden = "testdata/scenario.golden"
	got := map[string]string{}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			got[v.name] = scenario(&tree.Driver{Host: v.mount(), Fail: t.Fatalf})
		})
	}
	ref := got[variants[0].name]
	if *update {
		if err := os.WriteFile(golden, []byte(ref), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range variants {
		if got[v.name] != string(want) {
			t.Errorf("%s differs from %s:\n%s", v.name, golden, got[v.name])
		}
	}
}

// BenchmarkToggleOne measures one checkbox click in a list of 1000 tasks:
// the cost of a small update in a big screen.
func BenchmarkToggleOne(b *testing.B) {
	for _, v := range variants {
		b.Run(v.name, func(b *testing.B) {
			d := &tree.Driver{Host: v.mount(), Fail: b.Fatalf}
			for i := range 1000 {
				d.Type("Новая задача", fmt.Sprintf("Задача %d", i))
				d.Submit("Новая задача")
			}
			b.ResetTimer()
			for b.Loop() {
				d.Toggle("Задача 500")
			}
		})
	}
}

// TestTabSwitchDraft documents a real difference: where unsaved form edits
// live. In A they are signals local to the screen and die with it; in B and C
// they are part of long-lived state.
func TestTabSwitchDraft(t *testing.T) {
	want := map[string]string{"A-signals": "Гофер", "B-rebuild": "Черновик", "C-elm": "Черновик"}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			d := &tree.Driver{Host: v.mount(), Fail: t.Fatalf}
			d.Select("Раздел", "Настройки")
			d.Type("Имя", "Черновик")
			d.Select("Раздел", "Задачи")
			d.Select("Раздел", "Настройки")
			if got := tree.Find(d.Host.Root(), "Имя").Value; got != want[v.name] {
				t.Errorf("name after tab switch = %q, want %q", got, want[v.name])
			}
		})
	}
}
