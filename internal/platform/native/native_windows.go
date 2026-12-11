package native

import (
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/win32"
)

func newDriver() (platform.Driver, error) { return win32.New(), nil }
