package main

// Spike 1.5 on macOS: the ime scene is the shared field; MagoView adopts
// NSTextInputClient and forwards keys to its NSTextInputContext. The system
// input method draws its candidate window at firstRectForCharacterRange.

import (
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

func init() {
	extraScenes["ime"] = func(options) (renderer, error) {
		return newIMEField("macOS. Источник ввода — Ctrl+Пробел или 🌐; японский и китайский добавляются в Настройках → Клавиатура → Источники ввода.",
			[]string{"Helvetica Neue", "Hiragino Sans", "PingFang SC", "sans-serif"})
	}
}

type nsRange struct{ Location, Length uint }

const nsNotFound = 1<<63 - 1 // NSIntegerMax

func utf16Len(s string) uint { return uint(len(utf16.Encode([]rune(s)))) }

// goStringFromNS reads an NSString or NSAttributedString.
func goStringFromNS(obj objc.ID) string {
	if obj == 0 {
		return ""
	}
	if objc.Send[bool](obj, sel("isKindOfClass:"), objc.ID(objc.GetClass("NSAttributedString"))) {
		obj = obj.Send(sel("string"))
	}
	p := objc.Send[*byte](obj, sel("UTF8String"))
	if p == nil {
		return ""
	}
	var b []byte
	for q := p; *q != 0; q = nextByte(q) {
		b = append(b, *q)
	}
	return string(b)
}

// textInputMethods implements NSTextInputClient on MagoView. Ranges are in
// UTF-16 code units of the field's text (committed text, then the preedit).
func textInputMethods() []objc.MethodDef {
	noIME := func() bool { return state == nil || state.ime == nil }
	return []objc.MethodDef{
		{Cmd: sel("insertText:replacementRange:"), Fn: func(_ objc.ID, _ objc.SEL, str objc.ID, _ nsRange) {
			if noIME() {
				return
			}
			state.ime.SetPreedit("", 0)
			if s := goStringFromNS(str); s != "" {
				state.ime.Commit(s)
				eventf("ime: commit %q", s)
			}
		}},
		{Cmd: sel("setMarkedText:selectedRange:replacementRange:"), Fn: func(_ objc.ID, _ objc.SEL, str objc.ID, selRange, _ nsRange) {
			if noIME() {
				return
			}
			s := goStringFromNS(str)
			state.ime.SetPreedit(s, runesInUTF16Prefix(s, int(selRange.Location)))
		}},
		{Cmd: sel("unmarkText"), Fn: func(objc.ID, objc.SEL) {
			if noIME() {
				return
			}
			if p := state.ime.Preedit(); p != "" {
				state.ime.Commit(p)
				state.ime.SetPreedit("", 0)
			}
		}},
		{Cmd: sel("hasMarkedText"), Fn: func(objc.ID, objc.SEL) bool {
			return !noIME() && state.ime.Preedit() != ""
		}},
		{Cmd: sel("markedRange"), Fn: func(objc.ID, objc.SEL) nsRange {
			if noIME() || state.ime.Preedit() == "" {
				return nsRange{nsNotFound, 0}
			}
			return nsRange{utf16Len(state.ime.Text()), utf16Len(state.ime.Preedit())}
		}},
		{Cmd: sel("selectedRange"), Fn: func(objc.ID, objc.SEL) nsRange {
			if noIME() {
				return nsRange{0, 0}
			}
			return nsRange{utf16Len(state.ime.Text()), 0}
		}},
		{Cmd: sel("validAttributesForMarkedText"), Fn: func(objc.ID, objc.SEL) objc.ID {
			return objc.ID(objc.GetClass("NSArray")).Send(sel("array"))
		}},
		{Cmd: sel("attributedSubstringForProposedRange:actualRange:"), Fn: func(objc.ID, objc.SEL, nsRange, uintptr) objc.ID {
			return 0
		}},
		{Cmd: sel("characterIndexForPoint:"), Fn: func(objc.ID, objc.SEL, cgPoint) uint { return nsNotFound }},
		{Cmd: sel("firstRectForCharacterRange:actualRange:"), Fn: func(self objc.ID, _ objc.SEL, _ nsRange, _ uintptr) NSRect {
			if noIME() {
				return NSRect{}
			}
			// Caret in backing pixels, top-left origin → view points, bottom-left
			// origin → window → screen.
			c := state.ime.CaretRect()
			s := state.scale
			b := objc.Send[NSRect](self, sel("bounds"))
			r := NSRect{Origin: cgPoint{float64(c.Min.X) / s, b.Size.H - float64(c.Max.Y)/s},
				Size: cgSize{float64(c.Dx()) / s, float64(c.Dy()) / s}}
			inWindow := objc.Send[NSRect](self, sel("convertRect:toView:"), r, objc.ID(0))
			return objc.Send[NSRect](state.window, sel("convertRectToScreen:"), inWindow)
		}},
		{Cmd: sel("doCommandBySelector:"), Fn: func(_ objc.ID, _ objc.SEL, cmd objc.SEL) {
			if noIME() {
				return
			}
			switch cmd {
			case sel("deleteBackward:"):
				state.ime.Backspace()
			case sel("cancelOperation:"):
				state.ime.Clear()
			}
		}},
	}
}

func nextByte(p *byte) *byte { return (*byte)(unsafe.Add(unsafe.Pointer(p), 1)) }
