package gallery

import (
	"slices"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/ui"
)

// library is the tree of the gallery: folders, places and hosts, as in
// a connection manager.
type library struct {
	kids     map[string][]string
	items    map[string]m3.TreeItem
	open     map[string]bool
	selected string
}

func newLibrary() *library {
	l := &library{kids: map[string][]string{}, items: map[string]m3.TreeItem{}, open: map[string]bool{}}
	folder := func(id, label string, ic icons.Icon, col paint.Color, kids ...string) {
		l.items[id] = m3.TreeItem{Label: label, Icon: ic, IconColor: col, Count: len(kids)}
		l.kids[id] = kids
	}
	host := func(id string, ic icons.Icon, detail string, star bool) {
		it := m3.TreeItem{Label: id, Icon: ic, Detail: detail}
		if star {
			it.Badge, it.BadgeLabel = icons.Star, "Favorites"
		}
		l.items[id] = it
	}
	folder("clients", "Clients", icons.Folder, 0, "daisy", "vector")
	folder("daisy", "Daisy Ltd", icons.Work, paint.Hex(0xB26A00), "london")
	folder("london", "London, DC 1", icons.LocationOn, paint.Hex(0x2E7D32), "daisy.local")
	folder("daisy.local", "daisy.local", icons.Lan, paint.Hex(0x1565C0), "web-01", "web-02", "dc-01", "db-01")
	host("web-01", icons.Terminal, "web-01.daisy.local", true)
	host("web-02", icons.Terminal, "web-02.daisy.local", false)
	host("dc-01", icons.DesktopWindows, "dc-01.daisy.local", false)
	folder("db-01", "db-01", icons.Storage, paint.Hex(0x6A1B9A), "console", "files")
	host("console", icons.Terminal, "db-01.daisy.local", false)
	l.items["files"] = m3.TreeItem{Label: "Files", Icon: icons.SwapVert, Detail: "db-01",
		Badge: icons.Extension, BadgeColor: paint.Hex(0xB26A00), BadgeLabel: "Module missing"}
	folder("vector", "Vector Inc", icons.Work, paint.Hex(0xB26A00), "ts-01")
	host("ts-01", icons.DesktopWindows, "ts-01.vector.corp", true)
	folder("infra", "Infrastructure", icons.Folder, 0, "nas", "router")
	host("nas", icons.Terminal, "nas.lan", false)
	host("router", icons.Terminal, "192.168.1.1", false)
	for _, id := range []string{"clients", "daisy", "london", "daisy.local"} {
		l.open[id] = true
	}
	l.selected = "web-01"
	return l
}

func (l *library) parent(id string) string {
	for p, kids := range l.kids {
		if slices.Contains(kids, id) {
			return p
		}
	}
	return ""
}

var libraryRoots = []string{"clients", "infra"}

// move puts id before, into or after target.
func (l *library) move(id, target string, pos m3.DropPos) {
	from := l.parent(id)
	l.kids[from] = slices.DeleteFunc(slices.Clone(l.kids[from]), func(s string) bool { return s == id })
	if pos == m3.DropInto {
		l.kids[target] = append(slices.Clone(l.kids[target]), id)
		l.open[target] = true
	} else {
		to := l.parent(target)
		kids := slices.Clone(l.kids[to])
		i := slices.Index(kids, target)
		if pos == m3.DropAfter {
			i++
		}
		l.kids[to] = slices.Insert(kids, i, id)
	}
	for p, it := range l.items {
		if _, ok := l.kids[p]; ok {
			it.Count = len(l.kids[p])
			l.items[p] = it
		}
	}
}

func (l *library) tree() m3.Tree[string] {
	return m3.Tree[string]{
		Label: "Library", Roots: libraryRoots, Selected: l.selected,
		Children:   func(id string) []string { return l.kids[id] },
		Item:       func(id string) m3.TreeItem { return l.items[id] },
		Expanded:   func(id string) bool { return l.open[id] },
		OnExpand:   func(id string, open bool) { l.open[id] = open },
		OnSelect:   func(id string) { l.selected = id },
		OnActivate: func(string) {},
		// Hosts go into folders only; folders stay at the top two levels.
		CanDrop: func(_, target string, pos m3.DropPos) bool {
			_, folder := l.kids[target]
			if pos == m3.DropInto {
				return folder
			}
			return l.parent(target) != ""
		},
		OnDrop: l.move,
		// A right click, the Menu key or Shift+F10.
		Menu: func(id string) []m3.MenuItem {
			_, folder := l.kids[id]
			return []m3.MenuItem{
				{Label: "Connect", Icon: icons.PlayArrow, Disabled: folder, OnClick: func() { l.selected = id }},
				{Label: "Expand", Disabled: !folder || l.open[id], OnClick: func() { l.open[id] = true }},
				{Label: "Collapse", Disabled: !folder || !l.open[id], OnClick: func() { l.open[id] = false }},
				{Label: "Delete", Icon: icons.Delete, Divider: true, Disabled: true},
			}
		},
		EmptyMenu: []m3.MenuItem{{Label: "New folder", Icon: icons.Folder, Disabled: true}},
	}
}

func treeSection(l *library) ui.Node { return ui.Box{Width: 420, Height: 400, Child: l.tree()} }
