package gallery

import (
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/ui"
)

// progress shows progress indicators and badges.
func (g *Components) progress() []ui.Node {
	row := func(gap float32, kids ...ui.Node) ui.Node {
		r := ui.Row(kids...)
		r.Gap, r.Cross = gap, ui.CrossCenter
		return r
	}
	linear := func(p m3.Progress) ui.Node { return ui.Box{Width: 420, Child: p} }
	// The state in shape and in words: the indicator is decoration.
	status := func(s m3.Status, label string) ui.Node {
		return row(8, m3.StatusIndicator{Status: s}, m3.Text{Text: label, Style: m3.BodyMedium})
	}
	return []ui.Node{
		linear(m3.Progress{Label: "Nothing", Value: 0}),
		linear(m3.Progress{Label: "Upload", Value: g.upload}),
		linear(m3.Progress{Label: "Done", Value: 1}),
		linear(m3.Progress{Label: "Connecting", Indeterminate: true}),
		row(24,
			m3.Progress{Kind: m3.CircularProgress, Label: "Syncing", Value: 0.65},
			m3.Progress{Kind: m3.CircularProgress, Label: "Search", Indeterminate: true},
			m3.Progress{Kind: m3.CircularProgress, Label: "A little", Value: 0.25, Size: 24},
			m3.Button{Kind: m3.Tonal, Label: "10% more", OnClick: func() { g.upload = min(g.upload+0.1, 1) }},
		),
		row(32,
			m3.Badged{Child: m3.Icon{Icon: icons.Notifications}, Badge: m3.Badge{Dot: true, Label: "There are new ones"}},
			m3.Badged{Child: m3.Icon{Icon: icons.Mail}, Badge: m3.Badge{Count: 3}},
			m3.Badged{Child: m3.Icon{Icon: icons.Mail}, Badge: m3.Badge{Count: 1200}},
			m3.IconButton{Icon: icons.Notifications, Label: "Notifications", Badge: m3.Badge{Count: 7, Label: "7 new"},
				OnClick: func() {}},
			row(8, m3.Text{Text: "SSH plugin"}, m3.Badge{Text: "New"}),
		),
		row(16, status(m3.StatusOK, "Online"), status(m3.StatusOff, "Offline"), status(m3.StatusBusy, "Connecting"),
			status(m3.StatusWarning, "Slow"), status(m3.StatusError, "Error")),
	}
}
