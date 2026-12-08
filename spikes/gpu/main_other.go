//go:build !linux

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "spike 1.2 has a window only for Linux/Wayland so far")
	os.Exit(1)
}
