package m3_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// The selected last tab closes, and the owner leaves Selected past the
// end for a build, or clamps it, or closes the only tab.
func TestCloseLastTab(t *testing.T) {
	for _, secondary := range []bool{false, true} {
		for _, scrollable := range []bool{false, true} {
			for _, clamp := range []bool{false, true} {
				t.Run(fmt.Sprintf("secondary=%v,scrollable=%v,clamp=%v", secondary, scrollable, clamp), func(t *testing.T) {
					names := []string{"one", "two", "three"}
					sel := 2
					w := newWinIn(t, "en", fn(func() ui.Node {
						var tabs []m3.Tab
						for i, n := range names {
							tabs = append(tabs, m3.Tab{Label: n, OnClose: func() {
								names = slices.Delete(slices.Clone(names), i, i+1)
								if clamp {
									sel = max(min(sel, len(names)-1), 0)
								}
							}})
						}
						return m3.Tabs{Tabs: tabs, Selected: sel, OnSelect: func(i int) { sel = i }, Secondary: secondary, Scrollable: scrollable}
					}), 400, 100, false)
					w.settle()
					for len(names) > 0 {
						last := names[len(names)-1]
						b := w.find(ui.RoleTab, last).Bounds
						w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(center(w.find(ui.RoleTab, last))), Button: ui.ButtonMiddle, Buttons: ui.ButtonMiddle, Time: w.now})
						w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(center(w.find(ui.RoleTab, last))), Button: ui.ButtonMiddle, Time: w.now})
						w.settle()
						if slices.Contains(names, last) {
							t.Fatalf("%s at %v did not close", last, b)
						}
					}
				})
			}
		}
	}
}
