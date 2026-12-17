package ui

import (
	"testing"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui/key"
)

func TestCommandLabels(t *testing.T) {
	mac, win, lin := BehaviorFor("darwin"), BehaviorFor("windows"), BehaviorFor("linux")
	palette := Shortcut{Rune: 'k', Key: key.K, Primary: true, Mods: key.ModShift}
	for _, c := range []struct {
		s             Shortcut
		mac, win, lin string
	}{
		{Shortcut{Command: CommandUndo}, "⌘Z", "Ctrl+Z", "Ctrl+Z"},
		{Shortcut{Command: CommandRedo}, "⇧⌘Z", "Ctrl+Y", "Ctrl+Shift+Z"},
		{Shortcut{Command: CommandSettings}, "⌘,", "Ctrl+,", "Ctrl+,"},
		{Shortcut{Command: CommandQuit}, "⌘Q", "", "Ctrl+Q"},
		{Shortcut{Command: CommandFindNext}, "⌘G", "F3", "F3"},
		{Shortcut{Command: CommandSaveAs}, "⇧⌘S", "Ctrl+Shift+S", "Ctrl+Shift+S"},
		{palette, "⇧⌘K", "Ctrl+Shift+K", "Ctrl+Shift+K"},
		{Shortcut{Key: key.Enter}, "↩", "Enter", "Enter"},
		{Shortcut{Key: key.Delete, Mods: key.ModAlt}, "⌥⌦", "Alt+Del", "Alt+Del"},
		{Shortcut{Key: key.F5, Mods: key.ModCtrl | key.ModShift}, "⌃⇧F5", "Ctrl+Shift+F5", "Ctrl+Shift+F5"},
		{Shortcut{Key: key.Digit1, Mods: key.ModSuper}, "⌘1", "Win+1", "Super+1"},
		{Shortcut{}, "", "", ""},
	} {
		if got := c.s.Label(mac); got != c.mac {
			t.Errorf("%+v on macOS: %q, want %q", c.s, got, c.mac)
		}
		if got := c.s.Label(win); got != c.win {
			t.Errorf("%+v on Windows: %q, want %q", c.s, got, c.win)
		}
		if got := c.s.Label(lin); got != c.lin {
			t.Errorf("%+v on Linux: %q, want %q", c.s, got, c.lin)
		}
	}
	if n := len(CommandKeys(CommandRedo, "windows")); n != 2 {
		t.Errorf("redo on Windows has %d combinations, want Ctrl+Y and Ctrl+Shift+Z", n)
	}
}

func TestCommandMatches(t *testing.T) {
	press := func(k key.Code, r rune, mods key.Modifiers) KeyEvent {
		return KeyEvent{Key: k, Rune: r, Mods: mods, Pressed: true}
	}
	redo := Shortcut{Command: CommandRedo}
	for _, c := range []struct {
		os   string
		ev   KeyEvent
		want bool
	}{
		{"windows", press(key.Y, 'y', key.ModCtrl), true},
		{"windows", press(key.Z, 'z', key.ModCtrl|key.ModShift), true},
		{"linux", press(key.Y, 'y', key.ModCtrl), true},
		{"darwin", press(key.Z, 'z', key.ModSuper|key.ModShift), true},
		{"darwin", press(key.Y, 'y', key.ModSuper), false},
		{"darwin", press(key.Z, 'z', key.ModCtrl|key.ModShift), false},
		{"linux", press(key.Z, 'я', key.ModCtrl|key.ModShift|key.ModNumLock), true}, // Russian layout
		{"linux", press(key.Z, 'z', key.ModCtrl), false},
		{"linux", KeyEvent{Key: key.Y, Rune: 'y', Mods: key.ModCtrl}, false}, // a release
	} {
		if got := redo.Matches(c.ev, BehaviorFor(c.os)); got != c.want {
			t.Errorf("redo on %s, %v %q %v: %v", c.os, c.ev.Key, c.ev.Rune, c.ev.Mods, got)
		}
	}
	if (Shortcut{Command: CommandQuit}).Matches(press(key.F4, 0, key.ModAlt), BehaviorFor("windows")) {
		t.Error("quit took Alt+F4 from the system on Windows")
	}
}

func TestHistory(t *testing.T) {
	var list []string
	var h History
	add := func(s string) {
		h.Do(Edit{Label: "+" + s,
			Redo: func() { list = append(list, s) },
			Undo: func() { list = list[:len(list)-1] }})
	}
	add("a")
	add("b")
	if len(list) != 2 || h.UndoLabel() != "+b" || h.CanRedo() {
		t.Fatalf("after two: %v %q %v", list, h.UndoLabel(), h.CanRedo())
	}
	h.Undo()
	if len(list) != 1 || h.RedoLabel() != "+b" || h.UndoLabel() != "+a" {
		t.Fatalf("undo: %v %q %q", list, h.RedoLabel(), h.UndoLabel())
	}
	h.Redo()
	h.Undo()
	add("c") // a new change forgets what was undone
	if h.CanRedo() || h.Redo() || len(list) != 2 || list[1] != "c" {
		t.Fatalf("new change: %v redo %v", list, h.CanRedo())
	}
	h.Undo()
	h.Undo()
	if h.Undo() || len(list) != 0 || h.CanUndo() {
		t.Fatalf("undo all: %v", list)
	}
	h.Clear()
	if h.CanRedo() {
		t.Error("Clear kept the redo steps")
	}

	h = History{Limit: 3}
	for _, s := range []string{"1", "2", "3", "4", "5"} {
		add(s)
	}
	n := 0
	for h.Undo() {
		n++
	}
	if n != 3 || len(list) != 2 {
		t.Errorf("limit 3: undid %d steps, left %v", n, list)
	}
}

// The window-wide undo keys take back the application's changes, and a
// focused field keeps them for its text.
func TestHistoryShortcuts(t *testing.T) {
	var h History
	rows, text := 3, ""
	remove := func() {
		h.Do(Edit{Redo: func() { rows-- }, Undo: func() { rows++ }})
	}
	hr := newHarness(t, fn(func() Node {
		return Shortcuts{Keys: h.Shortcuts(), Child: Column(Box{Width: 200, Child: TextInput{Value: &text}}, button("Удалить", remove))}
	}), 300, 200)
	for _, os := range []string{"linux", "windows", "darwin"} {
		hr.w.env.Behavior = BehaviorFor(os)
		sc := hr.w.env.Behavior.Shortcut
		btn := hr.find(func(n Node) bool { _, ok := n.(Clickable); return ok })[0]
		hr.click(center(btn))
		hr.click(center(btn))
		if rows != 1 {
			t.Fatalf("%s: %d rows after two removals", os, rows)
		}
		hr.key(key.Z, 'z', sc)
		if rows != 2 {
			t.Errorf("%s: undo: %d rows", os, rows)
		}
		redo := Shortcut{Command: CommandRedo}.combos(os)[0]
		mods := redo.mods | sc
		hr.key(redo.k, redo.r, mods)
		if rows != 1 {
			t.Errorf("%s: redo: %d rows", os, rows)
		}
		hr.key(key.Z, 'z', sc)
		hr.key(key.Z, 'z', sc)
		if rows != 3 {
			t.Fatalf("%s: undo all: %d rows", os, rows)
		}
	}

	// In the field the keys undo typing, not the removal.
	btn := hr.find(func(n Node) bool { _, ok := n.(Clickable); return ok })[0]
	hr.click(center(btn))
	in := hr.find(func(n Node) bool { _, ok := n.(TextInput); return ok })[0]
	hr.click(center(in))
	hr.typeText("слово")
	hr.key(key.Z, 'z', hr.w.env.Behavior.Shortcut)
	if text != "" || rows != 2 {
		t.Errorf("in the field: text %q, %d rows", text, rows)
	}
}

// On macOS a Control click is a right click: buttons do not take it.
func TestContextClick(t *testing.T) {
	mac, lin := BehaviorFor("darwin"), BehaviorFor("linux")
	left := PointerEvent{Kind: PointerPress, Button: ButtonLeft, Mods: key.ModCtrl | key.ModCapsLock}
	right := PointerEvent{Kind: PointerPress, Button: ButtonRight}
	if !mac.IsContextClick(left) || lin.IsContextClick(left) {
		t.Error("Control click: a context click on macOS only")
	}
	if !mac.IsContextClick(right) || !lin.IsContextClick(right) {
		t.Error("right click is a context click everywhere")
	}
	plain := left
	plain.Mods = 0
	if mac.IsContextClick(plain) {
		t.Error("a plain click is a context click on macOS")
	}

	clicks := 0
	hr := newHarness(t, fn(func() Node { return button("Кнопка", func() { clicks++ }) }), 300, 200)
	hr.w.env.Behavior = mac
	x, y := center(hr.find(func(n Node) bool { _, ok := n.(Clickable); return ok })[0])
	hr.w.Event(PointerEvent{Kind: PointerPress, Pos: paint.Pt(x, y), Button: ButtonLeft, Buttons: ButtonLeft, Mods: key.ModCtrl})
	hr.w.Event(PointerEvent{Kind: PointerRelease, Pos: paint.Pt(x, y), Button: ButtonLeft, Mods: key.ModCtrl})
	hr.frame()
	if clicks != 0 {
		t.Error("a Control click on macOS clicked the button")
	}
	hr.click(x, y)
	if clicks != 1 {
		t.Errorf("a plain click: %d clicks", clicks)
	}
}
