package example

import (
	"github.com/mago-ui/mago/spikes/api/elm/m3"
	"github.com/mago-ui/mago/spikes/api/elm/ui"
	"github.com/mago-ui/mago/spikes/api/model"
)

var themes = []m3.Option[model.Theme]{
	m3.Choice(model.ThemeSystem, "Системная"), m3.Choice(model.ThemeLight, "Светлая"), m3.Choice(model.ThemeDark, "Тёмная"),
}

// SettingsModel is the form state.
type SettingsModel struct {
	Saved, Edit model.Settings
}

type (
	nameChanged     string
	emailChanged    string
	themeSelected   model.Theme
	notifyToggled   bool
	fontSizeChanged float64
	save            struct{}
	reset           struct{}
)

// UpdateSettings applies one message.
func UpdateSettings(m SettingsModel, msg ui.Msg) SettingsModel {
	switch msg := msg.(type) {
	case nameChanged:
		m.Edit.Name = string(msg)
	case emailChanged:
		m.Edit.Email = string(msg)
	case themeSelected:
		m.Edit.Theme = model.Theme(msg)
	case notifyToggled:
		m.Edit.Notify = bool(msg)
	case fontSizeChanged:
		m.Edit.FontSize = float64(msg)
	case save:
		m.Saved = m.Edit
	case reset:
		m.Edit = m.Saved
	}
	return m
}

// ViewSettings builds the form.
func ViewSettings(m SettingsModel) ui.Node {
	e := m.Edit
	dirty := m.Edit != m.Saved

	return m3.Column(
		m3.TextField("Имя", e.Name, func(s string) ui.Msg { return nameChanged(s) },
			m3.Error(model.ValidateName(e.Name))),
		m3.Segmented("Тема", e.Theme, themes, func(t model.Theme) ui.Msg { return themeSelected(t) }),
		m3.Switch("Уведомления на почту", e.Notify, func(v bool) ui.Msg { return notifyToggled(v) }),
		ui.If(e.Notify, m3.TextField("Email", e.Email, func(s string) ui.Msg { return emailChanged(s) },
			m3.Error(model.ValidateEmail(e.Email)))),
		m3.Slider("Размер шрифта", e.FontSize, 12, 20, func(v float64) ui.Msg { return fontSizeChanged(v) }),
		m3.Row(
			m3.FilledButton("Сохранить", save{}, m3.Disabled(!dirty || !e.Valid())),
			m3.TextButton("Сбросить", reset{}, m3.Disabled(!dirty)),
		),
		m3.Text(model.Status(dirty)),
	)
}
