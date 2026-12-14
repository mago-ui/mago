package ui

import (
	"fmt"
	"strings"
	"testing"
)

type semApp struct {
	n        int
	name     string
	password string
}

func (a *semApp) Build() Node {
	button := func(caption string, f func()) Node {
		return Clickable{OnClick: f, Content: func(Interaction) Node {
			return Pad(All(8), Row(Describe(Semantics{Hidden: true}, Label("★")), Label(caption)))
		}}
	}
	return Column(
		Describe(Semantics{Role: RoleHeading}, Label(fmt.Sprintf("Нажато %d раз", a.n))),
		button("Ещё", func() { a.n++ }),
		Describe(Semantics{Label: "Сбросить счётчик"}, button("×", func() { a.n = 0 })),
		Clickable{Disabled: true, OnClick: func() { a.n = 100 }, Content: func(Interaction) Node { return Label("Нельзя") }},
		Describe(Semantics{Label: "Имя"}, Pad(All(4), TextInput{Value: &a.name})),
		Describe(Semantics{Label: "Пароль"}, TextInput{Value: &a.password, Kind: InputPassword}),
		Describe(Semantics{Hidden: true}, Label("украшение")),
	)
}

func TestSemanticsTree(t *testing.T) {
	a := &semApp{name: "Гофер", password: "секрет"}
	h := newHarness(t, a, 300, 400)
	root := h.w.Semantics()
	want := `window
  heading "Нажато 0 раз"
  button "Ещё"
  button "Сбросить счётчик"
  button "Нельзя" disabled
  textfield "Имя" value="Гофер"
  textfield "Пароль" password
`
	if got := root.String(); got != want {
		t.Errorf("tree:\n%s\nwant:\n%s", got, want)
	}

	more := root.Find(RoleButton, "Ещё")
	if more.Actions != ActionActivate|ActionFocus {
		t.Errorf("button actions %b", more.Actions)
	}
	if b := more.Bounds; b.X0 != 0 || b.W() <= 0 || b.H() <= 0 || more.Offscreen {
		t.Errorf("button bounds %v offscreen %v", b, more.Offscreen)
	}
	id := more.ID

	// Activate, as a screen reader does; the window builds again.
	for range 2 {
		if !h.w.Act(id, ActionActivate) {
			t.Fatal("Act failed")
		}
	}
	h.frame()
	root = h.w.Semantics()
	if root.Find(RoleHeading, "Нажато 2 раз") == nil {
		t.Errorf("after two activations:\n%s", root)
	}
	if n := root.Find(RoleButton, "Ещё"); n.ID != id {
		t.Errorf("button ID %d after a rebuild, was %d", n.ID, id)
	}
	// The renamed button keeps the action of the one it describes.
	h.w.Act(root.Find(RoleButton, "Сбросить счётчик").ID, ActionActivate)
	if a.n != 0 {
		t.Errorf("count %d after reset", a.n)
	}
	// Disabled widgets and missing actions refuse.
	if h.w.Act(root.Find(RoleButton, "Нельзя").ID, ActionActivate) || a.n != 0 {
		t.Error("a disabled button was activated")
	}
	if h.w.Act(id, ActionIncrement) || h.w.Act(12345, ActionActivate) {
		t.Error("Act did what it cannot")
	}

	// Focus moves keyboard focus.
	h.frame()
	root = h.w.Semantics()
	if !h.w.Act(root.Find(RoleTextField, "Имя").ID, ActionFocus) {
		t.Fatal("focus refused")
	}
	h.typeText("!")
	h.frame()
	root = h.w.Semantics()
	if f := root.Find(RoleTextField, "Имя"); !f.Focused || f.Value != "Гофер!" {
		t.Errorf("field after focus and typing: %s", f)
	}
}

func TestSemanticsOffscreen(t *testing.T) {
	h := newHarness(t, fn(func() Node {
		var rows []Node
		for i := range 50 {
			rows = append(rows, Sized(0, 30, Label(fmt.Sprintf("строка %d", i))))
		}
		return Scroll{Child: Column(rows...)}
	}), 200, 100)
	s := h.w.Semantics().String()
	if !strings.Contains(s, `text "строка 0"`+"\n") || !strings.Contains(s, `text "строка 49" offscreen`) {
		t.Errorf("scrolled list:\n%s", s)
	}
}
