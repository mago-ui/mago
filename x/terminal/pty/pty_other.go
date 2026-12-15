//go:build !linux

package pty

import (
	"os"
	"os/exec"
)

func start(*exec.Cmd, int, int) (*PTY, error) { return nil, ErrUnsupported }

func resize(*os.File, int, int) error { return ErrUnsupported }
