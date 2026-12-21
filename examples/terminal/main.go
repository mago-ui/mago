// Command terminal is a terminal on the local shell: x/terminal's View
// over a pseudoterminal (Linux).
package main

import (
	"io"
	"log"
	"os"
	"os/exec"

	"github.com/mago-ui/mago/app"
	"github.com/mago-ui/mago/theme"
	"github.com/mago-ui/mago/ui"
	"github.com/mago-ui/mago/x/terminal"
	"github.com/mago-ui/mago/x/terminal/pty"
)

func main() {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "COLORTERM=truecolor")
	p, err := pty.Start(cmd, 80, 24)
	if err != nil {
		log.Fatal(err)
	}
	term := terminal.New(80, 24)
	term.OnReply = func(b []byte) { _, _ = p.Write(b) }
	go func() {
		_, _ = io.Copy(term, p) // ends with an error when the shell does
		os.Exit(0)              // the shell ended
	}()
	root := fn(func() ui.Node {
		return ui.Builder(func(cx *ui.Ctx) ui.Node {
			t := theme.New(theme.Options{Dark: cx.Env().Dark})
			return theme.Provide(t, terminal.View{Term: term, Label: "Terminal",
				OnInput:  func(b []byte) { _, _ = p.Write(b) },
				OnResize: func(cols, rows int) { _ = p.Resize(cols, rows) }})
		})
	})
	if err := app.Run(app.Options{Title: "Terminal", Language: "en", Width: 900, Height: 560}, root); err != nil {
		log.Fatal(err)
	}
}

type fn func() ui.Node

func (f fn) Build() ui.Node { return f() }
