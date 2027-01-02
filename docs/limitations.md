# Known limitations

What does not work yet in `v0.1.0-alpha.1`, checked against the code. If something else gets in your way, please [open an issue](https://github.com/mago-ui/mago/issues) with the output of `mago version` and `mago doctor`.

## Before you choose Mago

- **The API will change.** Any alpha release may break your code. There is no compatibility promise before 1.0.
- **Screen readers do not work.** Components describe themselves, and tests use that, but nothing passes it on to NVDA, VoiceOver or Orca. Do not use Mago yet where accessibility is required.
- **One window per program.**
- **macOS is experimental.** Tests with real windows pass on Apple silicon. It has hardly been used by hand yet, and on Intel it has only been built.
- **Programs are not signed.** Windows and macOS warn about them when they are downloaded. There are no installers either: `mago ship` is a stub.

## Workarounds

| Limitation | What to do |
|---|---|
| Scroll positions and the text of fields do not survive the restarts of `mago run` | Keep your own values with `ui.Keep` |

## Clipboard

- On Wayland `ui.OnClipboard` hears changes only while a window of the application has the keyboard focus, and when it gets it.
- On macOS `WriteLazy` cannot promise files.
- On X11 data larger than one request (256 KB) is not sent to other applications (no INCR sending yet): big images and big promised data stay in the application.
- Clipboard managers read text at once, so text promised with `WriteLazy` may be asked for before anyone pastes it.

## Components

- `m3.Tree` selects one row, not several.
- `m3.SegmentedButton` has a single choice.
- `m3.RichText` links cannot be reached with the keyboard, and rich text cannot be selected; plain `m3.Text` can (`Selectable`).
- `m3.Table` does not scroll sideways: columns that do not fit are cut off, so hide the least needed ones with `HideBelow`.
- There are no date and time pickers and no charts.
- Components follow the Material 3 edition of 2021, not M3 Expressive.

## Text

- Text uses the system's fonts, so it looks a little different on each system. To avoid that, bring your own with `app.Options.Fonts`.
- Characters that no installed font has show as boxes. `mago doctor` tells when fonts for Chinese and Japanese are missing.
- In right-to-left languages, an empty text field and sideways scrolling still start at the left.
- Tab characters show as one space. There is no spell checking.
- Components' own labels are in English and Russian only.

## Input

- Touch screens can press, but dragging a finger may not scroll. Pinch and rotate gestures do nothing.
- On Wayland and X11, scrolling stops when the fingers leave the touchpad.
- On X11, the touchpad scrolls in steps, and input methods need Fcitx 5 or IBus.
- Capturing input (`ui.InputCapture`):
  - On macOS the system's shortcuts need the application allowed in Privacy & Security, Accessibility, and the pointer can be locked but not confined. Secure input (a password field of another application) and the power key are never captured.
  - On X11 the relative motion of a locked pointer has the system's acceleration: there is no raw motion without XInput 2. Under XWayland the compositor decides whether an X client may grab the keyboard.
  - On Wayland the compositor may ask the user first and keeps a shortcut of its own that ends the capture.

## The system

- File dialogs on Linux need `xdg-desktop-portal`. They are not attached to the window, so they can end up behind it.
- Choosing a folder on Windows opens the old folder dialog.
- There is no system tray, no notifications and no printing.
- `x/terminal/pty`, which runs a local shell, works on Linux only. The terminal component itself works everywhere.
- On Linux the screen lock comes from logind and the screen savers of GNOME and KDE, so other desktops may not report it. The idle time comes from the Wayland compositor (`ext-idle-notify`), GNOME, or the X server's screen saver extension: Xwayland and KDE on X11 without that extension give none. The end of the session on Linux comes only as the loss of the display: there is no chance to ask before it.
- `mago build` writes no version information into Windows programs and makes no universal macOS binaries.

## Speed

Mago draws on the CPU and repaints only what changed. Ordinary interfaces run at the screen's rate. Large areas that change in every frame, such as full-screen animation on a 4K display, will use a lot of processor time. There is no GPU rendering yet.
