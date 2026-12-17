// Package cocoa is the macOS driver: AppKit windows, input, the input
// method (NSTextInputClient), the pasteboard, file panels and alerts,
// drag and drop and the application menu. AppKit is reached through the
// Objective-C runtime with github.com/ebitengine/purego, without cgo.
//
// Driver.Run must be called on the main thread: from the main function,
// not from another goroutine. The package locks the main goroutine to
// the main thread in its init, as AppKit requires.
//
// Frames of the software renderer go to the view's layer as CGImages.
// Native gives a CAMetalLayer for the GPU instead.
//
// Only the conversions in this file's siblings without a _darwin suffix
// build on other systems, for tests.
package cocoa
