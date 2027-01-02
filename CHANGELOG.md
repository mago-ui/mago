# Changelog

## Unreleased

- Capturing input for a remote screen:
  - On X11 it now works: the keyboard is grabbed, so the window manager's shortcuts reach the window, and the pointer is kept in the element or locked. The remote machine's cursor is shown.
  - On macOS the system's shortcuts (⌘Tab, ⌃←) now come too, through an event tap. It needs the application allowed in System Settings, Privacy & Security, Accessibility. The system asks the user the first time; after that `Env.CaptureNeedsPermission` tells the application to say so.
  - `InputCapture.Release` gives the capture back, as the host key of a virtual machine does. Ctrl and Alt pressed together and let go release by default, so Ctrl+Alt with another key still reaches the remote machine. A click on the element takes the capture again. `CaptureRelease.Label` writes the keys for a hint such as "Ctrl+Alt gives them back".
- The clipboard holds more than text:
  - `ui.ImageClipboard`, `ui.FileClipboard`, `ui.SecretClipboard` and `ui.LazyClipboard` are what the system's clipboard can do besides text: `Env.Clipboard` implements them on Windows, macOS, X11 and Wayland.
  - Files are read and written as Explorer, Finder and the file managers of Linux copy them.
  - `ui.WriteSecret` copies a password that the clipboard history and its cloud sync do not keep (Windows), that clipboard managers leave alone (macOS, KDE).
  - `WriteLazy` promises data that is asked for only when something pastes it: a file on a remote machine is fetched then.
  - `ui.OnClipboard` hears when the clipboard changes, from another application or this one; `Env.ClipboardWatched` tells whether the system says.
  - A window without a clipboard of its own, as in tests, gets a `ui.MemClipboard` that holds all of these.
- `ui.Framebuffer.UpdateBGRA` takes pixels in BGRA, as remote desktop protocols send them, and copies them row by row; `UpdateBGRAAlpha` takes them with alpha. `Update`, `Fill` and `CopyRect` work by rows too, and `CopyRect` is right when the rectangles overlap. Many updates between two frames copy each tile once. The software renderer draws pictures that are not rotated by rows. A 1080p remote screen now updates and draws in 9 ms a frame, 13 ms scaled, where it took 34 and 49.
- `ui.Env.Primary` is the primary selection of X11 and Wayland (`zwp_primary_selection`): the text selected last, which the middle button pastes. It is nil on other systems. The terminal view puts what is selected there, and the middle button pastes it.
- `x/terminal` speaks more of xterm:
  - Synchronized output (mode 2026) holds the screen back while a program redraws it, so `tmux` and `vim` no longer flicker. DECRQM tells programs which modes are on.
  - Hyperlinks (OSC 8) are underlined under the pointer and open with Ctrl+click through `View.OnLink`. Only the schemes in `View.LinkSchemes` are opened: http, https and mailto by default. `Control.PointerLink` serves a context menu.
  - Programs can ask for the foreground, background and cursor colors (OSC 10, 11, 12), which a View takes from its palette. Editors pick their theme by them.
  - A program can put text on the clipboard (OSC 52) only if the application sets `Terminal.OnClipboard`. Reading the clipboard is never allowed.
  - When the width changes, the scrollback and the main screen wrap again, so long lines no longer lose their ends. The cursor stays on its character.
  - `Cell` holds up to two combining marks in `Comb [2]rune`, not a string. A cell is 24 bytes instead of 40 and holds no pointers, so output runs twice as fast.
- `m3.Table` shows rows of cells under a header, building only the rows in view: a hundred thousand rows cost what a screenful does. Columns have widths the user drags, sort with a click on their header, align their text and hide in a narrow window. Several rows select with Ctrl, Shift, Ctrl+A, the arrows and typing; Enter and a double click activate them, a right click opens their menu, and they drag onto a folder row or out of the window. F2 and `TableControl.Edit` change a cell in place. Screen readers and `magotest` see a table of rows and cells, with the position of each row: `ui.Semantics` gains the roles `RoleTable`, `RoleRow`, `RoleCell` and `RoleColumnHeader` and the fields `Index` and `Count`.
- `x/terminal`: `View.Control` lets the application act on the view from a context menu or a search bar: the selection (`HasSelection`, `Selection`, `SelectAll`, `ClearSelection`), `Copy` and `Paste`, and search through the scrollback (`Find`, `FindNext`, `FindPrevious`), with the matches highlighted. `View.OnPaste` sees every paste first, to ask before pasting several lines. `Terminal.Find` searches a terminal without a view. A selection now stays on its text as output scrolls it, and a view scrolled back stays on its lines. A full scrollback no longer slows output down: 100 MB now take seconds, not minutes.
- `ui.OnSession` hears the screen lock and unlock and the computer's sleep and wake, and `Env.IdleTime` tells how long the user has been away. They work on Windows, macOS and Linux (logind, the screen savers of GNOME and KDE, `ext-idle-notify` on Wayland, the X screen saver extension). `magotest` plays them with `ChangeSession` and `SetIdleTime`.
- Tabs: `Tab.Status` shows a status indicator before the label, and `Tab.Menu` is the tab's context menu. With `Tabs.OnMove`, tabs reorder by dragging or with Ctrl+Shift+Page Up and Page Down. Scrollable tabs that do not fit get a button listing them all.
- `ui.PointerInterceptor` lets an element take a press from the element below it once the press turns into a drag.
- `ui.Translator` gives the application's words for the labels components show on their own ("Close", "Cut"): provide one with `ui.Provide`. `m3.Words` lists them all, for a test that finds the missing ones. `ui.MenuItem.Text` now takes the `*ui.Ctx` instead of a `Locale`.
- `m3.Tree` takes `Menu` and `EmptyMenu`: a right click selects the row and opens its menu at the pointer, the Menu key and Shift+F10 open it at the selected row, and below the rows opens the empty menu. `m3.ContextMenu` gains `OnOpen` and `KeyAt` for lists like it.
- `ui.AutoFocus` gives the focus to the first field inside it when it appears, and again when its `Again` value changes.
- `ui.CloseGuard` asks before the window closes: from its close button, Alt+F4, ⌘Q or the buttons of `m3.TitleBar`. `Env.Close` closes the window from the program. On Windows the end of the session waits for the answer. `magotest` plays it with `RequestClose` and `Closed`.

## v0.1.0-alpha.1 (2026-12-23)

The first public release of Mago: desktop applications in Go that look like Material 3, on Windows, macOS and Linux, with no cgo and no C compiler.

**This is an early alpha.** Try it and tell us what breaks, but do not build a product on it yet. The API will change, and [some things are missing](docs/limitations.md): screen readers, signing and more than one window among them.

### Try it

You need [Go](https://go.dev/dl/) 1.27 or newer.

```bash
go install github.com/mago-ui/mago/cmd/mago@v0.1.0-alpha.1
mago new example.org/hello
cd hello
mago run
```

The [guide](docs/guide.md) goes on from there.

### What is in it

- **Material 3 components** in package `m3`: buttons, text fields, lists, chips, navigation, tabs, dialogs, sheets, menus, progress and more, checked against Google's design tokens.
- **For the desktop:** resizable panes, a tree, a command palette, a settings dialog, menu bars, a title bar of your own.
- **Themes from one color:** light, dark and high contrast, following the system.
- **Text:** Chinese and Japanese through the system's input methods, right-to-left scripts, color emoji; selectable text, and the edit menu of text fields.
- **The system:** file dialogs, clipboard, drag and drop between applications, and passwords in the system's store.
- **The `mago` command:** `new`, `run` with hot reload that keeps your state, `build` for any system from any other, and `doctor`.
- **`magotest`:** tests of windows without a screen, with snapshots.

### Systems

| System | State |
|---|---|
| Linux, Wayland and X11 | Run by hand on KDE |
| Windows 10 and 11 | Tests with real windows pass; not yet tried widely by people |
| macOS 13 and newer | Tests with real windows pass on Apple silicon; experimental |
