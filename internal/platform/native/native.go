// Package native picks the platform driver of the OS the program runs on.
package native

import "github.com/mago-ui/mago/internal/platform"

// New returns the driver for this OS.
func New() (platform.Driver, error) { return newDriver() }
