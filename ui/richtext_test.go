package ui

import (
	"testing"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

func TestRichText(t *testing.T) {
	clicks := 0
	h := newHarness(t, fn(func() Node {
		return Column(RichText{Style: text.Style{Size: 16}, Spans: []TextSpan{
			{Text: "Наследует от "},
			{Text: "romashka.local", Style: text.Style{Weight: text.Bold}, OnClick: func() { clicks++ }},
			{Text: " · порт "},
			{Text: "2222", Style: text.Style{Family: "monospace"}, Color: paint.Hex(0x0000FF)},
		}})
	}), 600, 200)
	el := h.find(func(n Node) bool { _, ok := n.(RichText); return ok })[0]
	r := el.el.(*richElem)
	if s := h.w.Semantics().Find(RoleText, "Наследует от romashka.local · порт 2222"); s == nil {
		t.Fatalf("semantics:\n%s", h.w.Semantics())
	}
	// The link's box: its selection rectangles.
	lr := r.layout.Selection(r.starts[1], r.spans[1].End)[0]
	x, y := rect(el).X0+lr.X0+r.dx+lr.W()/2, rect(el).Y0+(lr.Y0+lr.Y1)/2
	h.pointer(PointerMove, x, y, 0)
	h.frame()
	if c := h.w.Cursor(); c != CursorPointer {
		t.Errorf("cursor over the link %v", c)
	}
	h.click(x, y)
	if clicks != 1 {
		t.Errorf("%d clicks on the link", clicks)
	}
	// Plain text is no link.
	h.click(rect(el).X0+3, y)
	if clicks != 1 {
		t.Errorf("a click off the link counted")
	}
	h.pointer(PointerMove, rect(el).X0+3, y, 0)
	h.frame()
	if c := h.w.Cursor(); c == CursorPointer {
		t.Errorf("pointing hand off the link")
	}
}
