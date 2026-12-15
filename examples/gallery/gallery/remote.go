package gallery

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/mago-ui/mago/m3"
	"github.com/mago-ui/mago/ui"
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
}

func newRemote() *remote {
	r := &remote{fb: ui.NewFramebuffer(640, 360), term: terminal.New(60, 12)}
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
	r.term.WriteString("\x1b[1mMago\x1b[0m — терминал x/terminal.\r\n" +
		"Команды: \x1b[1mhelp\x1b[0m, \x1b[1mcolors\x1b[0m, \x1b[1mls\x1b[0m, \x1b[1mclear\x1b[0m.\r\n")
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
			r.term.WriteString(fmt.Sprintf("\x1b[48;5;%dm  ", i))
		}
		r.term.WriteString("\x1b[0m\r\n┌──────────┐\r\n│ \x1b[38;2;255;140;0mtruecolor\x1b[0m│\r\n└──────────┘\r\n")
	case "clear":
		r.term.WriteString("\x1b[H\x1b[2J")
	default:
		r.term.WriteString(cmd + ": команда не найдена\r\n")
	}
}

func (r *remote) section() []ui.Node {
	surface := ui.Box{Width: 480, Height: 270, Child: ui.Surface{Buffer: r.fb, Label: "Удалённый экран",
		OnPointer: func(p ui.SurfacePointer) {
			if p.Kind == ui.PointerPress {
				r.clicks++
				r.fb.Fill(image.Rect(p.X-6, p.Y-6, p.X+6, p.Y+6), color.RGBA{0, 0, 0, 255})
			}
		}}}
	term := ui.Box{Width: 660, Height: 260, Child: terminal.View{Term: r.term, Label: "Терминал", OnInput: r.input}}
	return []ui.Node{surface, m3.Text{Text: "Щелчок рисует на удалённом экране; терминал — игрушечная оболочка."}, term}
}
