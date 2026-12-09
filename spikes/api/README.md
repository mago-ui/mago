# Прототип 1.6. API и модель состояния

Одно и то же приложение написано на трёх вариантах API. В приложении две вкладки:

- «Задачи»: список дел с фильтром, отметкой «готово», удалением и кнопкой «Очистить готовые».
- «Настройки»: форма с проверкой полей, условным полем, кнопками «Сохранить» и «Сбросить».

| | Вариант | Откуда идея | Код |
|---|---|---|---|
| **A** | Сигналы: компонент выполняется один раз, меняются только места, которые читают изменённый сигнал | SolidJS, Vue, Leptos | `signals/` |
| **B** | Обычные Go-структуры: после каждого события экран перестраивается заново | Flutter (`StatefulWidget`), Gio | `rebuild/` |
| **C** | Elm-архитектура: Model, Msg, Update, View | Elm, bubbletea | `elm/` |

Чтобы сравнивать только API, остальное у всех вариантов общее:

- `model/` — предметная логика: проверка полей, фильтр.
- `tree/` — дерево виджетов без окна.
- В каждом варианте свой `ui` (модель состояния) и свой маленький `m3` (виджеты).

Один сценарий в `scenario_test.go` прогоняет все три варианта. Он нажимает кнопки, вводит текст и переключает вкладки, а после ключевых шагов снимает дерево виджетов. Все три варианта на каждом шаге дают одно и то же дерево, и оно совпадает с эталоном `testdata/scenario.golden`.

```sh
cd spikes
go test ./api/                      # сценарий во всех трёх вариантах
go test ./api/ -run TestScenario -update   # переписать эталон
go test ./api/ -run XXX -bench .    # стоимость обновления
```

## Одна и та же форма настроек

**A. Сигналы**

```go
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
```

**B. Обычные структуры и перестроение**

```go
type SettingsForm struct {
	saved, edit model.Settings
}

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
```

**C. Elm**

```go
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
```

Список задач во всех трёх вариантах лежит в `*/example/todo.go`.

## Замеры

Строки кода считаются без пустых строк, комментариев и импортов.

| | A. Сигналы | B. Перестроение | C. Elm |
|---|---|---|---|
| Приложение целиком | 114 | **88** | 158 |
| — задачи | 66 | **43** | 63 |
| — настройки | 37 | **23** | 51 |
| — корень с вкладками | **11** | 22 | 44 |
| Рантайм (`ui` + `m3`) | 296 | **107** | 152 |
| Отметить 1 задачу из 1000 | **0,50 мс**, 42 аллокации | 2,1 мс, 7 783 аллокации | 1,4 мс, 9 544 аллокации |

Бенчмарк учитывает и поиск узла в дереве, общий для всех вариантов. Важно не абсолютное время, а то, как растёт стоимость. В A затронута одна строка. В B и C перестраивается весь экран, все 1000 строк.

## Чем варианты отличаются на практике

**Что нужно выучить.**
- **A:** `State`, `Computed`, `Effect`, `Batch`, `If`, `For`, `VarOf`; разницу между `Get` и `Peek`; пары `Text`/`TextFn` и `Error`/`ErrorFn`.
- **B:** метод `Build`; привязку полей по указателю; `Host.Update` для горутин; `Key` для списков.
- **C:** Model, Msg, Update, View; `Map` для вложенных экранов.

**Условия и списки.**
- В B и C это обычные `if` и `for`.
- В A только `ui.If` и `ui.For` с замыканиями. Обычный `if notify.Get()` в теле компонента выполнится один раз и молча перестанет обновляться. Это главная ловушка A для новичка.
- Вторая ловушка A того же рода: передать значение вместо функции, то есть `Text(...)` вместо `TextFn(...)`. Компилятор пропустит, а текст застынет.

**Где живёт состояние.** Это проверяет тест `TestTabSwitchDraft`.
- **A:** сигналы, созданные внутри экрана, умирают вместе с ним. После переключения вкладок несохранённая правка в форме теряется. Чтобы её сохранить, состояние надо заранее выносить в отдельное хранилище, как сделано для задач (`Todos`).
- **B:** экраны — это поля родительской структуры, они живут сами по себе.
- **C:** всё состояние — одна модель.

**Обновления из горутин.**
- **C:** самое естественное: `Send(msg)` из любой горутины.
- **B:** `Host.Update(func(){...})`. Если забыть его и поменять поле прямо из горутины, получится гонка данных.
- **A:** нужен такой же диспетчер. В прототипе `Signal.Set` не потокобезопасен.

**Производительность.**
- **A** точечный по устройству.
- **B и C** перестраивают экран целиком. В продукте это лечится двумя мерами:
  - виртуализацией списков: строк, которые видно на экране, ~30, а не 1000. Она нужна в любом варианте;
  - перестроением только того компонента, чей обработчик сработал.

  Есть сложность: в B фреймворк не знает, какие поля изменились. Это решается сравнением результата `Build` или явным `ui.Memo`.

**Тесты.**
- **C:** `Update` — чистая функция, логика тестируется без UI.
- **B:** вызвать методы и `Build`.
- **A:** логику нужно тестировать вместе с рантаймом сигналов.

**Типобезопасность.**
- В C `switch msg.(type)` не проверяет, что разобраны все случаи: забытый `case` молча игнорирует сообщение.
- В C на каждое поле нужно отдельное сообщение и обёртка вида `func(s string) ui.Msg { return nameChanged(s) }`. Сократить её дженериками в Go нельзя: ограничение вида `~T` над параметром типа запрещено.
- В B указатель на элемент слайса (`&it.Done`) действителен только до следующего перестроения. Нельзя сохранять его или передавать в горутину.

**Общее для всех.** `go vet` ругается на литералы `m3.Option{v, "текст"}` без имён полей. Поэтому варианты выбора задаются через конструктор `m3.Choice(v, "текст")`. API компонентов нужно проектировать так, чтобы `vet` молчал.

## Предварительный вывод (до интервью)

**B — основной кандидат.**
- Самый короткий код приложения: на 23% короче A, на 44% короче C.
- Самый маленький рантайм.
- Это обычный Go: структуры, методы, `if`, `for`, указатели. Новых понятий почти нет.

Его слабое место — стоимость перестроения. Оно решается в ядре (шаг 5), а не в API приложения:
- перестраивать только компонент, где сработало событие;
- мемоизировать дочерние компоненты;
- виртуализировать списки.

Сигналы из A стоит оставить как дополнение. Компонент B, прочитавший `ui.State`, перестраивается при его изменении. Это нужно для общих данных между экранами и для частых обновлений: таймеры, прогресс, анимации. По сути это модель Jetpack Compose.

C стоит показать на интервью как контрольный вариант: многие Go-разработчики знают bubbletea. Но шума от сообщений в нём больше всего.

Это расходится с ориентиром шага 5 в `docs/implementation-plan.md`, где сейчас сигналы. План менять после интервью, решение записать в ADR.

## Вопросы для интервью

Полный сценарий интервью, карточки для показа, задачи на понимание и правило выбора варианта — в [`docs/interview-guide.md`](../../docs/interview-guide.md). Коротко: показать форму настроек в трёх вариантах (код выше), не говоря, какой вариант нам нравится, и спросить:

1. Какой вариант вы поняли быстрее всего? Где пришлось перечитывать?
2. Какой из них вы бы хотели поддерживать через год в команде из пяти человек?
3. Где, по-вашему, в каждом варианте легче всего ошибиться?
4. Как бы вы обновили список из горутины после HTTP-запроса в каждом варианте?
5. A: понятно ли, почему `if notify.Get()` в теле компонента не работает, а `ui.If` работает?
6. B: смущает ли привязка через указатель (`&e.Name`)? Ожидаете ли вы, что после обработчика экран перестроится сам?
7. C: приемлем ли тип сообщения на каждое поле формы ради чистой функции `Update`?
8. С каким UI-фреймворком вы работали: Fyne, Gio, bubbletea, React, Flutter, SwiftUI? Что в нём бесило больше всего?
