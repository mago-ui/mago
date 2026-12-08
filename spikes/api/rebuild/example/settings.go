package example

import (
	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/rebuild/m3"
	"github.com/mago-ui/mago/spikes/api/rebuild/ui"
)

var themes = []m3.Option[model.Theme]{
	m3.Choice(model.ThemeSystem, "Системная"), m3.Choice(model.ThemeLight, "Светлая"), m3.Choice(model.ThemeDark, "Тёмная"),
}

// SettingsForm edits a copy of the saved settings.
type SettingsForm struct {
	saved, edit model.Settings
}

// NewSettingsForm starts editing s.
func NewSettingsForm(s model.Settings) SettingsForm { return SettingsForm{saved: s, edit: s} }

// Build implements ui.Component.
func (f *SettingsForm) Build() ui.Node {
	e := &f.edit
	dirty := f.edit != f.saved

	return m3.Column(
		m3.TextField("Имя", &e.Name, m3.Error(model.ValidateName(e.Name))),
		m3.Segmented("Тема", &e.Theme, themes),
		m3.Switch("Уведомления на почту", &e.Notify),
		ui.If(e.Notify, m3.TextField("Email", &e.Email, m3.Error(model.ValidateEmail(e.Email)))),
		m3.Slider("Размер шрифта", &e.FontSize, 12, 20),
		m3.Row(
			m3.FilledButton("Сохранить", func() { f.saved = f.edit }, m3.Disabled(!dirty || !e.Valid())),
			m3.TextButton("Сбросить", func() { f.edit = f.saved }, m3.Disabled(!dirty)),
		),
		m3.Text(model.Status(dirty)),
	)
}
