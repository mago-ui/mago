package ui

import (
	"strings"

	"golang.org/x/text/language"

	"github.com/mago-ui/mago/paint"
	"github.com/mago-ui/mago/text"
)

// Provide makes v visible to every widget under child: Lookup with the
// same type T finds the nearest value provided above. A theme, a locale
// or a text style for a part of the screen are passed down this way.
//
// The value is read when widgets update, and every build updates the
// whole tree under a Provide, so a new value reaches all its readers at
// the next build.
func Provide[T any](v T, child Node) Node { return provider[T]{v, child} }

// Lookup returns the value of type T provided nearest above cx (not by
// cx itself), and false if there is none.
func Lookup[T any](cx *Ctx) (T, bool) {
	for c := cx.prov; c != nil; c = c.prov {
		if p, ok := c.el.(*providerElem[T]); ok {
			return p.v, true
		}
	}
	var zero T
	return zero, false
}

type provider[T any] struct {
	v     T
	child Node
}

func (provider[T]) NewElement() Element { return &providerElem[T]{} }

type providerElem[T any] struct {
	passThrough
	v T
}

// providing marks the elements of Provide.
type providing interface{ providing() }

func (*providerElem[T]) providing() {}

func (p *providerElem[T]) Update(cx *Ctx, n Node) {
	np := n.(provider[T])
	p.v = np.v
	cx.SetChildren(np.child)
}

// Builder is a node made by a function of its place in the tree, for
// widgets that read provided values or the Env:
//
//	ui.Builder(func(cx *ui.Ctx) ui.Node {
//		th, _ := ui.Lookup[Theme](cx)
//		return ui.Box{Color: th.Surface, Child: content}
//	})
//
// The function runs on every update of the builder: each build of its
// parent, and Ctx.Rebuild of an element above it.
type Builder func(cx *Ctx) Node

// NewElement implements Node.
func (Builder) NewElement() Element { return &builderElem{} }

type builderElem struct{ passThrough }

func (*builderElem) Update(cx *Ctx, n Node) { cx.SetChildren(n.(Builder)(cx)) }

// PassThrough lays out and paints the only child, if any, in the
// element's place. Elements outside this package embed it to wrap one
// child: a component built from other nodes. Such an element is laid
// out again only when its child changes.
type PassThrough struct{}

type passThrough = PassThrough

func (PassThrough) preciseLayout() {}

// Layout implements Element.
func (PassThrough) Layout(cx *Ctx, c Constraints) Size {
	if len(cx.kids) == 0 {
		return c.Min
	}
	s := cx.kids[0].Layout(c)
	cx.kids[0].Place(paint.Point{})
	return s
}

// Paint implements Element.
func (PassThrough) Paint(cx *Ctx, l *paint.List) { cx.PaintChildren(l) }

// Locale is the language and writing direction of the interface. The
// window's comes from the system (Env.Locale); Provide another for a
// part of the screen.
type Locale struct {
	// Language is a BCP 47 tag such as "ru-RU"; it selects language
	// specific glyph forms.
	Language string
	// RTL lays rows out from the right and makes text start at the
	// right: Arabic, Hebrew, Persian, Urdu.
	RTL bool
}

// NewLocale returns the locale of a BCP 47 or POSIX tag ("ar-EG",
// "ru_RU.UTF-8"), with the direction of its script. Tags that do not
// parse give a left-to-right locale with the tag as is.
func NewLocale(tag string) Locale {
	tag, _, _ = strings.Cut(tag, ".") // POSIX codeset
	tag, _, _ = strings.Cut(tag, "@") // POSIX modifier
	tag = strings.ReplaceAll(tag, "_", "-")
	t, err := language.Parse(tag)
	if err != nil {
		return Locale{Language: tag}
	}
	s, _ := t.Script()
	switch s.String() {
	case "Arab", "Hebr", "Thaa", "Syrc", "Nkoo", "Adlm", "Rohg", "Mand", "Samr", "Mend":
		return Locale{Language: t.String(), RTL: true}
	}
	return Locale{Language: t.String()}
}

// LocaleOf returns the locale provided nearest above cx, or the window's.
func LocaleOf(cx *Ctx) Locale {
	if l, ok := Lookup[Locale](cx); ok {
		return l
	}
	return cx.w.env.Locale
}

// Direction returns the text direction of the locale.
func (l Locale) Direction() text.Direction {
	if l.RTL {
		return text.RTL
	}
	return text.LTR
}

// DefaultText is the style of Text and TextInput under a Provide: their
// zero fields take its values, and its zero fields take the Env's.
type DefaultText struct {
	Style text.Style
	Color paint.Color
}

// DefaultTextOf returns the text defaults at cx with no zero fields
// left: the provided ones over the Env's, with the locale's language.
func DefaultTextOf(cx *Ctx) DefaultText {
	env := cx.w.env
	d, _ := Lookup[DefaultText](cx)
	d.Style = fillStyle(d.Style, env.TextStyle)
	if d.Style.Language == "" {
		d.Style.Language = LocaleOf(cx).Language
	}
	if d.Color == 0 {
		d.Color = env.TextColor
	}
	return d
}

// fillStyle fills the zero fields of st from d.
func fillStyle(st, d text.Style) text.Style {
	if st.Family == "" {
		st.Family = d.Family
	}
	if st.Size == 0 {
		st.Size = d.Size
	}
	if st.Weight == 0 {
		st.Weight = d.Weight
	}
	if st.LineHeight == 0 && st.Size == d.Size {
		st.LineHeight = d.LineHeight
	}
	if st.Language == "" {
		st.Language = d.Language
	}
	return st
}

// orColor returns c, or d if c is zero.
func orColor(c, d paint.Color) paint.Color {
	if c == 0 {
		return d
	}
	return c
}
