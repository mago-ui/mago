package native

import (
	"errors"

	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/wayland"
)

func newDriver() (platform.Driver, error) {
	if wayland.Available() {
		return wayland.New(), nil
	}
	return nil, errors.New("native: no Wayland session (WAYLAND_DISPLAY is not set); the X11 driver is not ported yet")
}
