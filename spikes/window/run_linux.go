package main

import (
	"fmt"
	"os"
)

const backendNames = "wayland, x11"

func run(o options) (stats, error) {
	switch o.backend {
	case "wayland":
		return runWayland(o)
	case "x11":
		return runX11(o)
	case "auto":
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			return runWayland(o)
		}
		return runX11(o)
	}
	return stats{}, fmt.Errorf("unknown backend %q (have: %s)", o.backend, backendNames)
}
