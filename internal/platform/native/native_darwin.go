package native

import (
	"github.com/mago-ui/mago/internal/platform"
	"github.com/mago-ui/mago/internal/platform/cocoa"
)

func newDriver() (platform.Driver, error) { return cocoa.New(), nil }
