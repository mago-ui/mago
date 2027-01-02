package gallery

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/ui"
)

// file is a row of the gallery's file table.
type file struct {
	name   string
	folder bool
	size   int
}

// files is the gallery's file table: ten thousand rows, which sort,
// select, drag into folders and rename in place.
type files struct {
	all      map[int]*file
	rows     []int
	selected []int
	sortCol  int
	desc     bool
	next     int
	status   string
	ctl      m3.TableControl[int]
}

func newFiles() *files {
	f := &files{all: map[int]*file{}}
	for _, n := range []string{"Documents", "Pictures", "Projects"} {
		f.add(&file{name: n, folder: true})
	}
	exts := []string{"txt", "png", "go", "pdf", "zip"}
	for i := range 10_000 {
		f.add(&file{name: fmt.Sprintf("file-%05d.%s", i, exts[i%len(exts)]), size: (i*7919)%100_000 + 1})
	}
	f.sort()
	return f
}

func (f *files) add(x *file) {
	f.all[f.next] = x
	f.rows = append(f.rows, f.next)
	f.next++
}

func (f *files) sort() {
	f.rows = slices.Clone(f.rows)
	slices.SortStableFunc(f.rows, func(a, b int) int {
		x, y := f.all[a], f.all[b]
		if x.folder != y.folder { // folders first, either way
			if x.folder {
				return -1
			}
			return 1
		}
		var c int
		switch f.sortCol {
		case 1:
			c = cmp.Compare(x.size, y.size)
		case 2:
			c = cmp.Compare(kind(x), kind(y))
		}
		if c == 0 {
			c = strings.Compare(strings.ToLower(x.name), strings.ToLower(y.name))
		}
		if f.desc {
			c = -c
		}
		return c
	})
}

func kind(x *file) string {
	if x.folder {
		return "Folder"
	}
	if i := strings.LastIndexByte(x.name, '.'); i >= 0 {
		return strings.ToUpper(x.name[i+1:]) + " file"
	}
	return "File"
}

func size(x *file) string {
	switch {
	case x.folder:
		return ""
	case x.size < 1024:
		return fmt.Sprintf("%d B", x.size)
	}
	return fmt.Sprintf("%.1f KB", float64(x.size)/1024)
}

func (f *files) table() m3.Table[int] {
	return m3.Table[int]{
		Label: "Files", Rows: f.rows, Selected: f.selected, Control: &f.ctl,
		Columns: []m3.TableColumn{
			{Title: "Name", Sortable: true, Editable: true, MinWidth: 120},
			{Title: "Size", Width: 100, Align: text.End, Sortable: true},
			{Title: "Type", Width: 120, Sortable: true, HideBelow: 480},
		},
		Cell: func(id, col int) m3.TableCell {
			x := f.all[id]
			switch col {
			case 0:
				if x.folder {
					return m3.TableCell{Text: x.name, Icon: icons.Folder}
				}
				return m3.TableCell{Text: x.name, Icon: icons.Description}
			case 1:
				return m3.TableCell{Text: size(x)}
			}
			return m3.TableCell{Text: kind(x)}
		},
		SortColumn: f.sortCol, SortDescending: f.desc,
		OnSort: func(col int, desc bool) {
			f.sortCol, f.desc = col, desc
			f.sort()
		},
		OnSelect: func(s []int) { f.selected = s },
		OnActivate: func(s []int) {
			f.status = fmt.Sprintf("Opened %s", f.all[s[0]].name)
			if len(s) > 1 {
				f.status += fmt.Sprintf(" and %d more", len(s)-1)
			}
		},
		CanDrop: func(_ []int, target int) bool { return f.all[target].folder },
		OnDrop: func(drag []int, target int) {
			f.rows = slices.DeleteFunc(slices.Clone(f.rows), func(id int) bool { return slices.Contains(drag, id) })
			f.selected = nil
			f.status = fmt.Sprintf("Moved %d to %s", len(drag), f.all[target].name)
		},
		OnEdit: func(id, _ int, s string) {
			if s = strings.TrimSpace(s); s != "" {
				f.all[id].name = s
				f.sort()
			}
		},
		Menu: func(s []int) []m3.MenuItem {
			return []m3.MenuItem{
				{Label: "Open", OnClick: func() { f.status = "Opened " + f.all[s[0]].name }},
				{Label: "Rename", Icon: icons.Edit, Disabled: len(s) != 1, OnClick: func() { f.ctl.Edit(s[0], 0) }},
				{Label: "Delete", Icon: icons.Delete, Divider: true, OnClick: func() {
					f.rows = slices.DeleteFunc(slices.Clone(f.rows), func(id int) bool { return slices.Contains(s, id) })
					f.selected = nil
				}},
			}
		},
		EmptyMenu: []m3.MenuItem{{Label: "New folder", Icon: icons.Folder, OnClick: func() {
			f.add(&file{name: "New folder", folder: true})
			f.sort()
		}}},
	}
}

func (f *files) section() []ui.Node {
	status := f.status
	if status == "" {
		status = fmt.Sprintf("%d items, %d selected", len(f.rows), len(f.selected))
	}
	return []ui.Node{
		ui.Box{Width: 620, Height: 400, Child: f.table()},
		m3.Text{Text: status, Style: m3.BodySmall},
	}
}
