# Guide

This guide builds a small program step by step, then shows what a larger one needs. The finished result is [`examples/todo`](../examples/todo/main.go): run it with `go run ./examples/todo`.

<img alt="The todo example: a list of tasks with a field to add one" src="images/todo-tasks.png" width="360"> <img alt="Its settings" src="images/todo-settings.png" width="360">

- [Start](#start)
- [How it works](#how-it-works)
- [Layout](#layout)
- [Text fields and checks](#text-fields-and-checks)
- [Lists](#lists)
- [Work in the background](#work-in-the-background)
- [Theme](#theme)
- [Keys, menus and undo](#keys-menus-and-undo)
- [The desktop](#the-desktop)
- [Languages](#languages)
- [Test](#test)
- [Build](#build)

## Start

You need Go 1.27 or newer. No C compiler.

```bash
go install github.com/mago-ui/mago/cmd/mago@latest
mago new example.org/counter
cd counter
mago run
```

A window opens. Edit `main.go`, save it, and the window restarts with the change in about a second. `mago doctor` tells what is missing if it does not open.

## How it works

Here is a whole program:

```go
package main

import (
	"fmt"
	"log"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Counter", Width: 320, Height: 200}, &Counter{}); err != nil {
		log.Fatal(err)
	}
}

// Counter is the program: its state is its fields.
type Counter struct {
	clicks int
}

// Build describes the window for the state as it is now.
func (c *Counter) Build() ui.Node {
	ui.Keep("clicks", &c.clicks) // survives the restarts of mago run

	col := ui.Column(
		m3.Text{Text: fmt.Sprintf("Clicked %d times", c.clicks), Style: m3.TitleLarge},
		m3.Button{Label: "Click", Icon: icons.Add, OnClick: func() { c.clicks++ }},
	)
	col.Gap, col.Cross = 16, ui.CrossCenter
	return ui.Centered(col)
}
```

There are two ideas:

1. **State is plain Go.** Keep it in struct fields, and change it in handlers such as `OnClick`.
2. **`Build` describes the whole window.** Mago calls it after every event, compares the result with what is on the screen, and redraws only what changed. You never update a widget by hand.

`Build` runs often, so keep it free of slow work. Components are ordinary structs: set the fields you need, and leave the rest.

Handlers and `Build` run on one goroutine, so state that only they touch needs no locks.

## Layout

| Node | What it does |
|---|---|
| `ui.Row`, `ui.Column` | place children one after another; set `Gap`, `Main` and `Cross` |
| `ui.Expanded` | takes the free space of a row or column |
| `ui.Pad` | adds space around a child |
| `ui.Box` | gives a size, a color, a border or rounded corners |
| `ui.Stack` | places children over each other |
| `ui.Scroll` | scrolls a child taller than its space |
| `ui.If` | shows a child only when a condition holds |

`Cross` says what happens across the direction: `ui.CrossCenter` centers, and `ui.Stretch` makes the children fill the width of a column.

Sizes are in logical pixels, so they look the same on every screen.

## Text fields and checks

A field edits the string you point it to. Check the value in `Build` and pass what is wrong as `Error`:

```go
package main

import (
	"log"
	"strings"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Sign up", Width: 400, Height: 320}, &Form{}); err != nil {
		log.Fatal(err)
	}
}

type Form struct {
	name, email string
	sent        bool
}

func (f *Form) problem() string {
	if f.email != "" && !strings.Contains(f.email, "@") {
		return "An address such as name@example.com"
	}
	return ""
}

func (f *Form) Build() ui.Node {
	ready := f.name != "" && f.email != "" && f.problem() == ""
	send := func() {
		if ready {
			f.sent = true
		}
	}
	col := ui.Column(
		m3.TextField{Label: "Name", Value: &f.name},
		m3.TextField{Label: "Email", Value: &f.email, Input: ui.InputEmail, Error: f.problem(), OnSubmit: send},
		m3.Button{Label: "Send", OnClick: send, Disabled: !ready},
		ui.If(f.sent, m3.Text{Text: "Thank you, " + f.name}),
	)
	col.Gap = 16
	return ui.Pad(ui.All(24), col)
}
```

`OnSubmit` runs on Enter. `Input: ui.InputPassword` hides the text and adds a button that shows it. A right click opens the field's Cut, Copy and Paste menu.

A field that should take the focus when its screen appears, such as the password of a login screen, goes in `ui.AutoFocus{Child: field}`. Set `Again` to a counter to focus it again, after a wrong password for one.

Components label some things themselves: "Close", "Cut", "Show password". They come in English, or Russian in a Russian locale. For another language, provide a `ui.Translator` above the page, `ui.Provide(ui.Translator(func(en string) string { return catalog[en] }), page)`, and check in a test that `catalog` has every one of `m3.Words()`.

A program that holds secrets can lock itself. `ui.OnSession{Do: func(c ui.SessionChange) {...}, Child: page}` hears `ui.SessionLock` and `ui.SessionSleep` (and their ends), and `cx.Env().IdleTime()` says how long the user has been away, where the system says. Use both, and a timer of your own as a fallback, because not every Linux desktop reports these.

Text that users may want to copy, such as an address or an error, takes `m3.Text{Text: s, Selectable: true}`.

Chinese, Japanese and Korean need nothing from you: the system's input method composes the text in the field, underlined, and shows its candidates at the caret.

## Lists

For more rows than fit the window, use `m3.LazyList`: it builds only the rows in view, so a million cost what a screenful does.

```go
package main

import (
	"fmt"
	"log"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
)

func main() {
	a := &Files{}
	for i := range 100_000 {
		a.names = append(a.names, fmt.Sprintf("file-%05d.txt", i))
	}
	if err := app.Run(app.Options{Title: "Files", Width: 400, Height: 600}, a); err != nil {
		log.Fatal(err)
	}
}

type Files struct {
	names    []string
	selected string
}

func (f *Files) Build() ui.Node {
	return m3.LazyList{
		Label: "Files",
		Count: len(f.names),
		Key:   func(i int) any { return f.names[i] },
		Item: func(i int) ui.Node {
			name := f.names[i]
			return m3.ListItem{Headline: name, Leading: icons.Folder, Selected: name == f.selected,
				OnClick: func() { f.selected = name }}
		},
	}
}
```

`Key` ties a row to its data. With it, a row keeps its focus and animations when others are added or removed. Use something that stays the same, such as an ID, and not the index.

The list needs a bounded height: in a column, wrap it in `ui.Expanded`.

## Work in the background

Never wait in a handler: the window would freeze. Start a goroutine, and hand the result back with `ui.Update`, which runs a function on the window's goroutine and rebuilds:

```go
package main

import (
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Fetch", Width: 480, Height: 240}, &Page{}); err != nil {
		log.Fatal(err)
	}
}

type Page struct {
	loading bool
	result  string
}

func (p *Page) load() {
	p.loading = true
	go func() {
		result := fetch("https://example.org/")
		ui.Update(func() { p.loading, p.result = false, result })
	}()
}

func fetch(url string) string {
	resp, err := http.Get(url)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("%s, %d bytes", resp.Status, n)
}

func (p *Page) Build() ui.Node {
	col := ui.Column(
		m3.Button{Label: "Load", OnClick: p.load, Disabled: p.loading},
		ui.If(p.loading, m3.Progress{Label: "Loading", Indeterminate: true}),
		m3.Text{Text: p.result},
	)
	col.Gap = 16
	return ui.Pad(ui.All(24), col)
}
```

For a value that changes often, such as progress or a clock, `ui.State[T]` is shorter: `Get` in `Build`, `Set` or `Change` from any goroutine.

## Theme

Without a theme, a program uses the baseline Material 3 colors, light or dark as the system is. To choose your own, make a theme from one color and provide it at the root:

```go
package main

import (
	"log"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Green", Width: 320, Height: 200}, &Green{}); err != nil {
		log.Fatal(err)
	}
}

type Green struct{ dark bool }

func (g *Green) Build() ui.Node {
	t := theme.New(theme.Options{Seed: paint.Hex(0x386A20), Dark: g.dark})
	return theme.Animated(t, ui.Builder(func(cx *ui.Ctx) ui.Node {
		// Builder gives the place in the tree, where theme.Of finds the theme.
		colors := theme.Of(cx).Colors
		return ui.Box{Width: ui.Inf, Height: ui.Inf, Color: colors.Surface, Align: ui.Center,
			Child: m3.Switch{Label: "Dark", Checked: g.dark, OnChange: func(on bool) { g.dark = on }}}
	}))
}
```

`theme.Animated` fades from one theme to the next; `theme.Provide` changes at once. `cx.Env()` tells what the system prefers: `Dark`, `Accent`, `ReduceMotion`.

Take colors from the theme by role, such as `Surface` and `OnSurface`, and not as fixed values: then dark and high contrast themes work by themselves.

## Keys, menus and undo

`ui.Shortcuts` handles keys anywhere under it. `Primary` means Ctrl, or ⌘ on macOS:

```go
ui.Shortcuts{
	Keys:  []ui.Shortcut{{Command: ui.CommandSave, Do: a.save}, {Rune: 'k', Key: key.K, Primary: true, Do: a.search}},
	Child: page,
}
```

A standard command such as `ui.CommandSave` takes the keys each system uses for it.

`m3.MenuBar` draws the application's menus in the window on Windows and Linux. On macOS the same menus go to the bar at the top of the screen.

`ui.History` is an undo stack for your own changes. Do a change through it, and add its shortcuts to the window:

```go
a.history.Do(ui.Edit{Label: "Delete", Redo: remove, Undo: putBack})
```

A text field keeps its own undo, and takes the keys while it has something to undo.

## The desktop

- **Files:** `ui.ChooseFiles` and `ui.ChooseSaveFile` open the system's dialogs and return at once; your function gets the paths.
- **Links:** `ui.OpenURI` opens a page in the browser.
- **Drag and drop:** `ui.DropTarget` takes files and text from other applications, and `Ctx.StartDrag` gives them.
- **Passwords:** the [`secret`](../secret) package keeps them in the system's store. Call it from a goroutine: the system may ask the user to unlock it.
- **Ask before closing:** put `ui.CloseGuard{Ask: func() bool {...}, Child: page}` around a window with work to lose. Return false from `Ask` to keep the window open and show a dialog; its button calls `cx.Env().Close()`. The close button, Alt+F4 and ⌘Q all ask, and on Windows the end of the session waits for the answer.
- **A title bar of your own:** set `app.Options.CustomTitleBar` and put `m3.TitleBar` at the top, with search, buttons or menus in it. Without it, on a system that draws no window frames (GNOME), Mago draws a plain title bar with the window's buttons.

## Languages

The interface follows the system's language: the writing direction, and the labels components have of their own, such as "Close". These are in English and Russian so far; elsewhere they are in English. `app.Options.Language` fixes the language, for a program that speaks only one.

Every component that has such a label lets you give another, for example `CloseLabel`.

## Test

`magotest` runs your window in a test, without a screen. It finds widgets as a screen reader does, by role and label. For the counter above:

```go
package main

import (
	"testing"

	"github.com/mago-ui/mago/magotest"
	"github.com/mago-ui/mago/ui"
)

func TestCounter(t *testing.T) {
	w := magotest.New(t, &Counter{}, magotest.Options{Width: 320, Height: 200})
	w.Click(w.Get(ui.RoleButton, "Click"))
	if w.FindText("Clicked 1 times") == nil {
		t.Errorf("the window shows\n%s", w.Semantics())
	}
}
```

`w.Snapshot("name")` compares the window with a picture in `testdata`. Run the tests with `MAGOTEST_UPDATE=1` to make or renew the pictures.

## Build

```bash
mago build                              # for this computer
mago build -os windows -arch amd64      # for another one
```

The result is in `dist`: an `.exe` with its icon, an `.app`, or a Linux program with its `.desktop` file. Its name, icon and version come from `mago.yaml`.

Programs are not signed yet, so Windows and macOS warn about ones downloaded from the internet.

## Next

- `go run ./examples/gallery` shows every component.
- [`examples/todo`](../examples/todo/main.go) puts this guide together.
- `go doc github.com/mago-ui/mago/m3.TextField` explains a component, and the same works for any other.
