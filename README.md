# Mago

Desktop applications in Go that look like [Material 3](https://m3.material.io/). One code base for Windows, macOS and Linux, with no cgo and no C compiler.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/gallery-dark.png">
  <img alt="The component gallery: buttons and icon buttons" src="docs/images/gallery-light.png" width="720">
</picture>

> [!WARNING]
> **Mago is an early alpha.** The API will change without notice. See [what works](#status) before you build on it.

## Why

- **Only Go.** `go build` is all it takes, and any system builds for any other with `GOOS`.
- **Material 3.** Buttons, fields, lists, navigation, dialogs, menus and more, checked against Google's design tokens, with dynamic color from one seed, light, dark and high contrast.
- **Made for the desktop.** Resizable panes, trees, a command palette, menu bars, an application-drawn title bar, drag and drop between applications.
- **Native where it counts.** Shortcuts, text editing, input methods, file dialogs and the macOS menu bar follow each system.
- **Hot reload and tests.** `mago run` restarts the program about a second after a save and keeps its state. `magotest` tests windows without a screen.

## Start

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
go install github.com/mago-ui/mago/cmd/mago@latest
mago new example.org/hello
cd hello
mago run
```

Edit `main.go` while it runs, and the window follows. `mago build` packages the program: an `.exe` with an icon, an `.app` or a Linux binary with its `.desktop` file. If something is missing, `mago doctor` says what.

## A program

State is in plain struct fields. `Build` describes the screen from them, and runs again after every event.

```go
package main

import (
	"fmt"
	"log"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
)

func main() {
	if err := app.Run(app.Options{Title: "Counter"}, &Counter{}); err != nil {
		log.Fatal(err)
	}
}

type Counter struct{ n int }

func (c *Counter) Build() ui.Node {
	return ui.Pad(ui.All(24), ui.Column(
		m3.Text{Text: fmt.Sprintf("Clicked %d times", c.n)},
		m3.Button{Label: "Click", OnClick: func() { c.n++ }},
	))
}
```

The [guide](docs/guide.md) goes on from here. To see every component, clone the repository and run `go run ./examples/gallery`.

## Status

| System | State |
|---|---|
| Linux, Wayland and X11 | Run by hand on KDE. On GNOME, windows need `CustomTitleBar`: without it they have no frame |
| Windows 10 and 11 | Tests with real windows pass in CI. Not yet tried widely by people |
| macOS 13 and newer | Tests with real windows pass in CI on Apple silicon. **Experimental** |

Not there yet:

- **Screen readers.** Components describe themselves, but nothing passes that on to the system.
- **GPU rendering.** Mago draws on the CPU and repaints only what changed.
- **Fonts of its own.** Text uses the system's fonts, so it differs a little between systems.
- **Several windows** in one program.
- **Signing and installers.** `mago ship` is a stub.
- **Mobile and web.**

## Packages

| Package | What it is |
|---|---|
| [`app`](app) | runs an application in a window |
| [`ui`](ui) | the core: nodes, layout, input, focus, semantics |
| [`m3`](m3) | the Material 3 components, and [`m3/icons`](m3/icons) |
| [`theme`](theme), [`motion`](motion) | design tokens, dynamic color, animation |
| [`paint`](paint), [`text`](text) | 2D drawing; fonts, layout and editing of text |
| [`magotest`](magotest) | tests of windows without a screen, with snapshots |
| [`secret`](secret) | passwords and keys in the system's store |
| [`x/terminal`](x/terminal) | a terminal emulator, less settled than the rest |

## Development

```bash
go test ./...
scripts/crosscheck.sh   # builds for every system and checks that nothing uses cgo
```

The [plan](docs/implementation-plan.md) and the [decisions](docs/adr/README.md) are in Russian.

## License

[Apache License 2.0](LICENSE). Material from other projects is listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Mago is not affiliated with Google. Material Design is a trademark of Google LLC.
