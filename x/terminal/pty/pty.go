// Package pty runs a program in a pseudoterminal, for a terminal.View
// on a local shell. It works on Linux; elsewhere Start fails.
package pty

import (
	"errors"
	"os"
	"os/exec"
)

// PTY is the controlling side of a pseudoterminal a program runs in:
// read its output, write its input.
type PTY struct {
	*os.File
	Cmd *exec.Cmd
}

// ErrUnsupported is returned where pseudoterminals are not implemented.
var ErrUnsupported = errors.New("pty: not supported on this system")

// Start runs cmd in a new pseudoterminal of cols×rows cells, as the
// session leader with the terminal as its controlling terminal.
func Start(cmd *exec.Cmd, cols, rows int) (*PTY, error) { return start(cmd, cols, rows) }

// Resize tells the program the terminal is now cols×rows cells.
func (p *PTY) Resize(cols, rows int) error { return resize(p.File, cols, rows) }
