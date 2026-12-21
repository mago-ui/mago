// Command dialogs opens what belongs to the system and no test can
// press: its file choosers, links and fullscreen, under a system title
// bar. It is a part of the manual test kit (testing/README.md), and logs
// every answer.
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func main() {
	log.SetFlags(log.Lmicroseconds)
	o := app.Options{Title: "Mago — системные диалоги", Width: 640, Height: 560}
	if err := app.Run(o, &dialogs{answer: "пока ничего"}); err != nil {
		log.Fatal(err)
	}
}

type dialogs struct {
	answer string
}

func (d *dialogs) say(what string, value any, err error) {
	d.answer = fmt.Sprintf("%s: %v", what, value)
	if err != nil {
		d.answer = fmt.Sprintf("%s: ошибка: %v", what, err)
	}
	log.Print(d.answer)
}

func (d *dialogs) open(what string, o ui.OpenOptions) func() {
	return func() {
		o.Title = what
		ui.ChooseFiles(o, func(paths []string, err error) {
			if len(paths) == 0 {
				paths = []string{"отменено"}
			}
			d.say(what, strings.Join(paths, "\n"), err)
		})
	}
}

// Build implements ui.Component.
func (d *dialogs) Build() ui.Node {
	return ui.Builder(func(cx *ui.Ctx) ui.Node {
		t := theme.New(theme.Options{Dark: cx.Env().Dark})
		return theme.Provide(t, ui.Builder(d.screen))
	})
}

func (d *dialogs) screen(cx *ui.Ctx) ui.Node {
	env := cx.Env()
	button := func(label string, do func()) ui.Node {
		return m3.Button{Kind: m3.Tonal, Label: label, OnClick: do}
	}
	text := []ui.FileFilter{{Name: "Текст", Patterns: []string{"*.txt", "*.md"}}, {Name: "Все файлы", Patterns: []string{"*"}}}
	images := []ui.FileFilter{{Name: "Картинки", Patterns: []string{"*.png", "*.jpg"}}}
	col := ui.Column(
		button("1. Открыть текстовый файл", d.open("Открыть текстовый файл", ui.OpenOptions{Filters: text})),
		button("2. Открыть несколько картинок", d.open("Открыть несколько картинок", ui.OpenOptions{Filters: images, Multiple: true})),
		button("3. Выбрать папку", d.open("Выбрать папку", ui.OpenOptions{Folders: true})),
		button("4. Сохранить как", func() {
			ui.ChooseSaveFile(ui.SaveOptions{Title: "Сохранить как", Name: "отчёт № 1.txt", Filters: text}, func(path string, err error) {
				if path == "" {
					path = "отменено"
				}
				d.say("Сохранить как", path, err)
			})
		}),
		button("5. Открыть ссылку", func() { d.say("Ссылка", "https://example.org/", ui.OpenURI("https://example.org/")) }),
		button("6. Во весь экран и обратно", func() {
			if env.SetFullscreen == nil {
				d.say("Во весь экран", "не поддерживается", nil)
				return
			}
			env.SetFullscreen(!env.Fullscreen)
		}),
		m3.Text{Text: "Последний ответ:", Style: m3.TitleSmall},
		m3.Text{Text: d.answer},
	)
	col.Gap = 8
	return ui.Box{Width: ui.Inf, Height: ui.Inf, Color: theme.Of(cx).Colors.Surface, Padding: ui.All(24), Child: col}
}
