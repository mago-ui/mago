package m3_test

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mago-ui/mago/examples/gallery/gallery"
	"github.com/mago-ui/mago/internal/gpu/soft"
	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/m3/icons"
	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
)

var update = flag.Bool("update", false, "rewrite the snapshots in testdata")

var (
	fontsOnce sync.Once
	fonts     *text.Fonts
)

func testFonts(t testing.TB) *text.Fonts {
	fontsOnce.Do(func() {
		fs := text.NewFonts()
		files, _ := filepath.Glob("../text/testdata/fonts/*.[ot]tf")
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := fs.Add(data); err != nil {
				t.Fatal(err)
			}
		}
		// The same fonts and looks on every OS.
		fs.SetFallback(text.DefaultFallback("linux")...)
		fonts = fs
	})
	return fonts
}

type fn func() ui.Node

func (f fn) Build() ui.Node { return f() }

// win is a window over root with a clock.
type win struct {
	*ui.Window
	now time.Duration
}

func newWin(t testing.TB, root ui.Component, w, h float32, dark bool) *win {
	env := &ui.Env{Fonts: testFonts(t), Dark: dark, Behavior: ui.BehaviorFor("linux")}
	ww := &win{Window: ui.NewWindow(root, env)}
	ww.Resize(ui.Size{W: w, H: h}, 1)
	ww.frame()
	return ww
}

func (w *win) frame() *paint.List {
	w.now += 16 * time.Millisecond
	l, _ := w.Frame(w.now)
	return l
}

// settle draws frames until nothing animates.
func (w *win) settle() *paint.List {
	l := w.frame()
	for i := 0; i < 200 && w.NeedsFrame(); i++ {
		if t, ok := w.Wake(); ok && t > w.now {
			w.now = t - 16*time.Millisecond
		}
		l = w.frame()
	}
	return l
}

func (w *win) click(x, y float32) {
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: w.now})
	w.frame()
}

func center(n *ui.SemNode) (float32, float32) {
	return (n.Bounds.X0 + n.Bounds.X1) / 2, (n.Bounds.Y0 + n.Bounds.Y1) / 2
}

func render(l *paint.List, w, h int) *image.RGBA {
	tg := soft.NewTarget(w, h)
	var r soft.Renderer
	r.Render(tg, l, []image.Rectangle{image.Rect(0, 0, w, h)})
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(tg.Pix); i += 4 {
		// Premultiplied BGRA to RGBA; the window background is opaque.
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = tg.Pix[i+2], tg.Pix[i+1], tg.Pix[i], tg.Pix[i+3]
	}
	return img
}

func snapshot(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	file := filepath.Join("testdata", name+".png")
	if *update {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	want, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if want.Bounds() != img.Bounds() {
		t.Fatalf("size %v, want %v", img.Bounds(), want.Bounds())
	}
	bad, worst := 0, 0
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r0, g0, b0, _ := want.At(x, y).RGBA()
			p := img.Pix[y*img.Stride+x*4:]
			d := max(abs(int(r0>>8)-int(p[0])), abs(int(g0>>8)-int(p[1])), abs(int(b0>>8)-int(p[2])))
			worst = max(worst, d)
			if d > 2 {
				bad++
			}
		}
	}
	if bad*1000 > img.Rect.Dx()*img.Rect.Dy() || worst > 32 {
		t.Errorf("%s: %d pixels differ by more than 2, worst %d; run with -update after an intended change", name, bad, worst)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// TestGallery draws the gallery in the light and dark baseline themes.
func TestGallery(t *testing.T) {
	for _, dark := range []bool{false, true} {
		page := &gallery.Components{}
		root := fn(func() ui.Node {
			th := theme.Default(dark)
			return theme.Provide(th, ui.Box{Width: ui.Inf, Height: ui.Inf, Color: th.Colors.Surface,
				Padding: ui.All(24), Child: page.Build()})
		})
		const W, H = 720, 7910
		w := newWin(t, root, W, H, dark)
		name := "gallery-light"
		if dark {
			name = "gallery-dark"
		}
		snapshot(t, name, render(w.settle(), W, H))
	}
}

func TestButtonClicks(t *testing.T) {
	var clicks int
	disabled := false
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(
			m3.Button{Label: "Подключиться", Icon: icons.PlayArrow, OnClick: func() { clicks++ }, Disabled: disabled},
			m3.FAB{Icon: icons.Add, Text: "Новое", OnClick: func() { clicks += 10 }},
		)
	}), 400, 300, false)
	tree := w.Semantics()
	b := tree.Find(ui.RoleButton, "Подключиться")
	if b == nil {
		t.Fatalf("no button in\n%s", tree)
	}
	if b.Bounds.H() != 48 { // a 40 dp button in its 48 dp touch target
		t.Errorf("button height %g", b.Bounds.H())
	}
	w.click(center(b))
	if clicks != 1 {
		t.Errorf("%d clicks", clicks)
	}
	w.Act(tree.Find(ui.RoleButton, "Новое").ID, ui.ActionActivate)
	if clicks != 11 {
		t.Errorf("%d clicks after the FAB", clicks)
	}
	disabled = true
	w.Invalidate()
	w.frame()
	w.click(center(w.Semantics().Find(ui.RoleButton, "Подключиться")))
	if clicks != 11 || !w.Semantics().Find(ui.RoleButton, "Подключиться").Disabled {
		t.Errorf("a disabled button clicked: %d", clicks)
	}
}

func TestIconButtonToggle(t *testing.T) {
	on := false
	w := newWin(t, fn(func() ui.Node {
		return m3.IconButton{Kind: m3.FilledIcon, Icon: icons.Star, Label: "Избранное", Toggle: true, Selected: on,
			OnClick: func() { on = !on }}
	}), 200, 200, false)
	n := w.Semantics().Find(ui.RoleButton, "Избранное")
	if n == nil || n.Checked != ui.Unchecked {
		t.Fatalf("toggle: %v", n)
	}
	w.click(center(n))
	if !on || w.Semantics().Find(ui.RoleButton, "Избранное").Checked != ui.Checked {
		t.Errorf("not toggled on")
	}
}

// fills returns the colors of the solid fills of a list.
func strokes(l *paint.List) int {
	n := 0
	for i := range l.Len() {
		if l.Op(i).Kind == paint.OpStroke {
			n++
		}
	}
	return n
}

func TestFocusRing(t *testing.T) {
	w := newWin(t, fn(func() ui.Node {
		return ui.Column(m3.Button{Label: "Первая", OnClick: func() {}}, m3.Button{Label: "Вторая", OnClick: func() {}})
	}), 400, 200, false)
	if n := strokes(w.settle()); n != 0 {
		t.Fatalf("%d strokes before focus", n)
	}
	w.Event(ui.KeyEvent{Key: key.Tab, Pressed: true})
	w.Event(ui.KeyEvent{Key: key.Tab})
	if n := strokes(w.settle()); n != 1 {
		t.Errorf("%d strokes with keyboard focus, want the ring", n)
	}
	// A click hides the ring.
	w.click(5, 190)
	if n := strokes(w.settle()); n != 0 {
		t.Errorf("%d strokes after a click", n)
	}
}

func TestRipple(t *testing.T) {
	w := newWin(t, fn(func() ui.Node { return m3.Button{Label: "Нажми", OnClick: func() {}} }), 300, 100, false)
	w.settle()
	b := w.Semantics().Find(ui.RoleButton, "Нажми")
	x, y := center(b)
	w.Event(ui.PointerEvent{Kind: ui.PointerMove, Pos: paint.Pt(x, y), Time: w.now})
	w.Event(ui.PointerEvent{Kind: ui.PointerPress, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Buttons: ui.ButtonLeft, Time: w.now})
	w.frame()
	w.frame()
	if _, ok := w.Wake(); !ok {
		t.Fatal("the ripple asks for no frames")
	}
	w.Event(ui.PointerEvent{Kind: ui.PointerRelease, Pos: paint.Pt(x, y), Button: ui.ButtonLeft, Time: w.now})
	frames := 0
	for ; frames < 100; frames++ {
		w.now += 16 * time.Millisecond
		w.Frame(w.now)
		if _, ok := w.Wake(); !ok && !w.NeedsFrame() {
			break
		}
	}
	// Spread (225 ms) then fade (150 ms), at 16 ms a frame.
	if frames < 15 || frames > 30 {
		t.Errorf("the ripple took %d frames", frames)
	}
}

func TestGallerySemantics(t *testing.T) {
	page := &gallery.Components{}
	w := newWin(t, fn(func() ui.Node { return page.Build() }), 720, 7400, false)
	s := w.Semantics().String()
	for _, want := range []string{
		`heading "Кнопки"`, `button "Основная"`, `button "Со значком"`, `button "Недоступна" disabled`,
		`button "Настройки"`, `button "Избранное" unchecked`, `button "Избранное" checked`,
		`button "Новое подключение"`, `button "Изменить"`, `image "add"`,
		`textfield "Адрес" (Имя или IP-адрес)`, `textfield "Порт" value="70000" (Число от 1 до 65535)`,
		`textfield "Пользователь" value="admin" disabled`, `button "Очистить"`,
		`checkbox "Запомнить" checked`, `checkbox "Все файлы" mixed`, `checkbox "Недоступен" checked disabled`,
		`radiogroup "Протокол"`, `radio "SSH" checked`, `radio "Telnet" unchecked disabled`,
		`switch "Wi-Fi" checked`, `switch "VPN" unchecked`, `slider "Качество" value="6" 6/0..10`,
		`slider "Недоступен" value="0.7" 0.7/0..1 disabled`,
		`textfield "Поиск подключений" value="srv"`, `radiogroup "Вид"`, `radio "Список" checked`,
		`radio "Светлая" unchecked disabled`, `combobox "Сортировка" value="По имени" (Порядок в библиотеке)`,
		`spinbutton "Порт" value="22" 22/1..65535`, `button "Имя хоста" value="srv-01"`,
		`switch "Подключаться при запуске" (Открывать сеанс при запуске приложения) checked`,
		`combobox "Сортировка" value="По имени"`, `button "Удалить"`, `button "Журнал подключений"`,
		`switch "Недоступно" checked disabled`,
		`button "srv-01 Приподнятая карточка, нажимается"`, `list "Подключения"`,
		`button "srv-01" (SSH · root) selected`, `listitem`, `checkbox unchecked`,
		`group "Действия и фильтры"`, `button "Открыть терминал"`, `checkbox "SSH" checked`,
		`checkbox "Telnet" unchecked disabled`, `button "прод" selected`, `button "Удалить: прод"`,
		`button "Удалить: архив" disabled`,
		`group "Библиотека"`, `slider "Библиотека" value="200" 200/160..320`, `group "Содержимое"`,
		`group "srv-01"`, `button "Свойства" unchecked`, `button "Библиотека" checked`,
		`tree "Библиотека"`, `treeitem "Клиенты" level=1 expanded`, `treeitem "romashka.local" level=4 expanded`,
		`treeitem "web-01" (web-01.romashka.local) level=5 selected`, `treeitem "db-01" level=5 collapsed`,
		`button "Диалог"`, `button "Нижний лист"`, `button "Ещё"`, `button "Синхронизировать"`,
		`progressbar "Загрузка" value="40%" 0.4/0..1`, `progressbar "Подключение"`, `progressbar "Синхронизация" value="65%"`,
		`text "Есть новые"`, `text "3"`, `text "999+"`, `button "Уведомления" (7 новых)`, `text "Новое"`,
		`button "Параметры"`, `button "Переместить в папку"`, `group "Системное хранилище секретов недоступно.`,
		`heading "Ничего не найдено"`, `button "Дополнительно" (Прокси, кодировка, keepalive) collapsed`,
		`heading "Палитра команд"`, `button "Палитра команд"`,
		`image "Удалённый экран"`, `textfield "Терминал" value="Mago — терминал x/terminal.`,
		`group "Подключения"`, `heading "Подключения"`, `tablist "Вид"`, `tab "Все" selected`,
		`tablist "Разделы"`, `tab "Библиотека" selected`, `tab "Сеансы" (2)`, `tablist "Mago"`,
		`tab "Все подключения" (24) selected`, `heading "Клиенты"`, `tab "Архив" disabled`,
		`heading "Большая, при прокрутке"`, `tablist "Подробности"`, `button "Модальная панель"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in\n%s", want, s)
		}
	}
}
