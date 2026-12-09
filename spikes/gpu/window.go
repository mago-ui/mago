package main

// window is the OS window the GPU surface is created for.
type window interface {
	// poll handles pending OS events without blocking.
	poll() error
	// pixelSize is the drawable size in physical pixels.
	pixelSize() (w, h int)
	shouldClose() bool
	// takeResize reports (once) that pixelSize changed.
	takeResize() bool
	// surfaceSource returns the WGPUSurfaceSource* struct for this OS; the
	// window keeps it alive.
	surfaceSource() uintptr
	// describe returns details for the log.
	describe() string
	// setRedraw gives the window a function that draws one frame. The
	// window calls it from inside OS modal loops (live resize and move on
	// Windows and macOS), where poll does not return and the main loop
	// stalls; without it the picture freezes while the edge is dragged.
	setRedraw(func())
}
