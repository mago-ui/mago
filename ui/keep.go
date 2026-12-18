package ui

import "github.com/mago-ui/mago/internal/hot"

// Keep keeps the value *ptr points to across the restarts of mago run:
// when a file changes, the command rebuilds the program, the running one
// saves the values kept, and the new one gets them back as it calls
// Keep with the same keys. Values go through JSON, so exported fields of
// plain types survive; a value whose type changed keeps its new one.
// Outside mago run Keep does nothing.
//
//	func (a *App) Build() ui.Node {
//		ui.Keep("count", &a.count)
//		…
//	}
func Keep[T any](key string, ptr *T) { hot.Keep(key, ptr) }
