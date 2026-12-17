//go:build !windows && !linux && !darwin

package native

import (
	"fmt"
	"runtime"

	"github.com/mago-ui/mago/internal/platform"
)

func newDriver() (platform.Driver, error) {
	return nil, fmt.Errorf("native: no platform driver for %s yet", runtime.GOOS)
}
