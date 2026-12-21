package gallery

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/ui/key"
	"github.com/mago-ui/mago/x/terminal"
)

// remote is the gallery's remote screen and terminal: a framebuffer with
// a test picture that clicks draw on, and a terminal on a toy shell that
// runs a few commands, so that the page needs no network or system
// shell.
type remote struct {
	fb     *ui.Framebuffer
	term   *terminal.Terminal
	line   []rune
	clicks int

	// capture takes the system's keys and locks the pointer while the
	// screen has the focus; locked motion draws from pen.
	capture bool
	pen     image.Point
	cursor  *ui.CursorImage
}

func newRemote() *remote {
	r := &remote{fb: ui.NewFramebuffer(640, 360), term: terminal.New(60, 12), pen: image.Pt(320, 180),
		cursor: &ui.CursorImage{Image: crosshair(), Hot: image.Pt(7, 7)}}
	// Bars of color over a gray ramp, like a test card.
	cols := []color.RGBA{{230, 230, 230, 255}, {230, 230, 0, 255}, {0, 230, 230, 255}, {0, 230, 0, 255},
		{230, 0, 230, 255}, {230, 0, 0, 255}, {0, 0, 230, 255}}
	for i, c := range cols {
		r.fb.Fill(image.Rect(i*640/7, 0, (i+1)*640/7, 270), c)
	}
	for i := range 16 {
		g := uint8(i * 17)
		r.fb.Fill(image.Rect(i*40, 270, (i+1)*40, 360), color.RGBA{g, g, g, 255})
	}
	// Short lines: the view narrows the terminal to its width, and
	// lines are cut, not reflowed.
	r.term.WriteString("\x1b[1mMago\x1b[0m: the x/terminal terminal.\r\n" +
		"Commands: \x1b[1mhelp\x1b[0m, \x1b[1mcolors\x1b[0m, \x1b[1mls\x1b[0m, \x1b[1mclear\x1b[0m.\r\n")
	r.prompt()
	return r
}

func (r *remote) prompt() { r.term.WriteString("\x1b[1;32mgallery\x1b[0m:\x1b[1;34m~\x1b[0m$ ") }

// input is the toy shell's line editor.
func (r *remote) input(b []byte) {
	for _, c := range string(b) {
		switch c {
		case '\r':
			r.term.WriteString("\r\n")
			r.run(strings.TrimSpace(string(r.line)))
			r.line = r.line[:0]
			r.prompt()
		case 0x7f, 0x08:
			if len(r.line) > 0 {
				r.line = r.line[:len(r.line)-1]
				r.term.WriteString("\b \b")
			}
		case 0x03:
			r.line = r.line[:0]
			r.term.WriteString("^C\r\n")
			r.prompt()
		default:
			if c >= 0x20 && c != 0x7f {
				r.line = append(r.line, c)
				r.term.WriteString(string(c))
			}
		}
	}
}

func (r *remote) run(cmd string) {
	switch cmd {
	case "":
	case "help":
		r.term.WriteString("help colors ls clear\r\n")
	case "ls":
		r.term.WriteString("\x1b[1;34mbin\x1b[0m  \x1b[1;32mconnect.sh\x1b[0m  notes.txt  \x1b[4mREADME\x1b[0m\r\n")
	case "colors":
		for i := range 16 {
			fmt.Fprintf(r.term, "\x1b[48;5;%dm  ", i)
		}
		r.term.WriteString("\x1b[0m\r\n┌──────────┐\r\n│ \x1b[38;2;255;140;0mtruecolor\x1b[0m│\r\n└──────────┘\r\n")
	case "clear":
		r.term.WriteString("\x1b[H\x1b[2J")
	default:
		r.term.WriteString(cmd + ": command not found\r\n")
	}
}

func (r *remote) section() []ui.Node {
	var capture ui.InputCapture
	if r.capture {
		capture = ui.InputCapture{Keys: true, Pointer: ui.PointerLock}
	}
	surface := ui.Box{Width: 480, Height: 270, Child: ui.Surface{Buffer: r.fb, Label: "Remote screen",
		Capture: capture, Cursor: r.cursor,
		OnPointer: func(p ui.SurfacePointer) {
			if p.Kind == ui.PointerPress {
				r.clicks++
				r.pen = image.Pt(p.X, p.Y)
				r.fb.Fill(image.Rect(p.X-6, p.Y-6, p.X+6, p.Y+6), color.RGBA{0, 0, 0, 255})
			}
		},
		// The right Ctrl gives the keys and the pointer back, as the
		// host key of a virtual machine does.
		OnKey: func(k ui.KeyEvent) {
			if k.Pressed && k.Key == key.ControlRight {
				r.capture = false
			}
		},
		OnRelative: func(m ui.RelativeMotionEvent) {
			r.pen = r.pen.Add(image.Pt(int(m.Delta.X), int(m.Delta.Y)))
			r.pen.X, r.pen.Y = min(max(r.pen.X, 0), 639), min(max(r.pen.Y, 0), 359)
			r.fb.Fill(image.Rect(r.pen.X-2, r.pen.Y-2, r.pen.X+2, r.pen.Y+2), color.RGBA{20, 20, 20, 255})
		}}}
	status := ui.Builder(func(cx *ui.Ctx) ui.Node {
		got := cx.Env().Captured
		text := "Capture is off."
		switch {
		case r.capture && (got.Keys || got.Pointer != ui.PointerFree):
			text = fmt.Sprintf("The system gave: keys %v, pointer %v. The right Ctrl gives them back.", yesNo(got.Keys), yesNo(got.Pointer == ui.PointerLock))
		case r.capture:
			text = "Click the screen: the capture holds while it has the focus."
		}
		return m3.Text{Text: text}
	})
	row := ui.Row(m3.Switch{Checked: r.capture, Label: "Capture input", OnChange: func(v bool) { r.capture = v }}, status)
	row.Gap, row.Cross = 12, ui.CrossCenter
	term := ui.Box{Width: 660, Height: 260, Child: terminal.View{Term: r.term, Label: "Terminal", OnInput: r.input}}
	return []ui.Node{surface, row,
		m3.Text{Text: "A click draws on the remote screen, and so does the mouse while captured; the terminal runs a toy shell."}, term}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// crosshair is the remote machine's cursor of the demo: a white cross
// with a black edge, seen on any picture.
func crosshair() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 15, 15))
	black, white := image.NewUniform(color.Black), image.NewUniform(color.White)
	draw.Draw(img, image.Rect(6, 0, 9, 15), black, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 6, 15, 9), black, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(7, 1, 8, 14), white, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(1, 7, 14, 8), white, image.Point{}, draw.Src)
	return img
}
