package example

import (
	"github.com/mago-ui/mago/spikes/api/model"
	"github.com/mago-ui/mago/spikes/api/signals/m3"
	"github.com/mago-ui/mago/spikes/api/signals/ui"
)

var themes = []m3.Option[model.Theme]{
	m3.Choice(model.ThemeSystem, "Системная"), m3.Choice(model.ThemeLight, "Светлая"), m3.Choice(model.ThemeDark, "Тёмная"),
}

// SettingsForm edits a copy of saved and writes it back on Save.
func SettingsForm(saved *ui.Signal[model.Settings]) ui.Node {
	s := saved.Peek()
	name, email := ui.State(s.Name), ui.State(s.Email)
	theme, notify, fontSize := ui.State(s.Theme), ui.State(s.Notify), ui.State(s.FontSize)

	edited := ui.Computed(func() model.Settings {
		return model.Settings{Name: name.Get(), Email: email.Get(), Theme: theme.Get(),
			Notify: notify.Get(), FontSize: fontSize.Get()}
	})
	dirty := ui.Computed(func() bool { return edited.Get() != saved.Get() })

	save := func() { saved.Set(edited.Get()) }
	reset := func() {
		s := saved.Get()
		name.Set(s.Name)
		email.Set(s.Email)
		theme.Set(s.Theme)
		notify.Set(s.Notify)
		fontSize.Set(s.FontSize)
	}

	return m3.Column(
		m3.TextField("Имя", name, m3.ErrorFn(func() string { return model.ValidateName(name.Get()) })),
		m3.Segmented("Тема", theme, themes),
		m3.Switch("Уведомления на почту", notify),
		ui.If(notify.Get, func() ui.Node {
			return m3.TextField("Email", email, m3.ErrorFn(func() string { return model.ValidateEmail(email.Get()) }))
		}),
		m3.Slider("Размер шрифта", fontSize, 12, 20),
		m3.Row(
			m3.FilledButton("Сохранить", save,
				m3.DisabledFn(func() bool { return !dirty.Get() || !edited.Get().Valid() })),
			m3.TextButton("Сбросить", reset, m3.DisabledFn(func() bool { return !dirty.Get() })),
		),
		m3.TextFn(func() string { return model.Status(dirty.Get()) }),
	)
}
