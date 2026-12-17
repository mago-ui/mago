package native

import (
	"errors"
	"fmt"
	"os"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/wayland"
	"github.com/mago-ui/mago/internal/platform/x11"
)

// newDriver picks Wayland where there is a compositor, and X11 where
// there is only an X server. MAGO_PLATFORM=wayland or x11 chooses.
func newDriver() (platform.Driver, error) {
	switch p := os.Getenv("MAGO_PLATFORM"); p {
	case "wayland":
		return wayland.New(), nil
	case "x11":
		return x11.New(), nil
	case "":
	default:
		return nil, fmt.Errorf("native: MAGO_PLATFORM=%q: want wayland or x11", p)
	}
	switch {
	case wayland.Available():
		return wayland.New(), nil
	case x11.Available():
		return x11.New(), nil
	}
	return nil, errors.New("native: no Wayland or X11 session (neither WAYLAND_DISPLAY nor DISPLAY is set)")
}
