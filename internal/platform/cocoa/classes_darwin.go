package cocoa

import (
	"fmt"

	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// registerClasses registers the Objective-C classes of the driver:
//
//   - MagoApplication, NSApplication that passes key releases with
//     Command held to the key window (AppKit keeps them otherwise);
//   - MagoAppDelegate: ⌘Q, the application's menu items and settings
//     notifications;
//   - MagoPasteboardProvider: the data of WriteLazy, when pasted;
//   - MagoView: the content view of every window, also its delegate,
//     its NSTextInputClient and its drag destination and source.
func registerClasses() error {
	_, err := objc.RegisterClass("MagoApplication", objc.GetClass("NSApplication"), nil, nil, []objc.MethodDef{
		{Cmd: sel("sendEvent:"), Fn: func(self objc.ID, cmd objc.SEL, ev objc.ID) {
			const keyUp = 11 // NSEventTypeKeyUp
			if objc.Send[uint](ev, sel("type")) == keyUp && objc.Send[uint](ev, sel("modifierFlags"))&flagCommand != 0 {
				if kw := self.Send(sel("keyWindow")); kw != 0 {
					kw.Send(sel("sendEvent:"), ev)
					return
				}
			}
			// Not self.SendSuper: it starts from the class of the object,
			// which key-value observing replaces with a subclass of
			// ours, and would call this method again without end.
			super := objcSuper{self, objc.GetClass("NSApplication")}
			objcMsgSendSuper(&super, cmd, ev)
		}},
	})
	if err != nil {
		return fmt.Errorf("cocoa: register MagoApplication: %w", err)
	}

	_, err = objc.RegisterClass("MagoAppDelegate", objc.GetClass("NSObject"), protocols("NSApplicationDelegate"), nil, []objc.MethodDef{
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(objc.ID, objc.SEL, objc.ID) uint {
			if d := current(); d != nil {
				d.q.Push(platform.QuitRequestEvent{})
			}
			return 0 // NSTerminateCancel: the application quits itself
		}},
		{Cmd: sel("applicationDidFinishLaunching:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			n.Send(sel("object")).Send(sel("activateIgnoringOtherApps:"), true)
		}},
		{Cmd: sel("menuItem:"), Fn: func(_ objc.ID, _ objc.SEL, item objc.ID) {
			if d := current(); d != nil {
				d.q.Push(platform.MenuEvent{ID: objc.Send[int](item, sel("tag"))})
			}
		}},
		{Cmd: sel("settingsChanged:"), Fn: func(objc.ID, objc.SEL, objc.ID) {
			if d := current(); d != nil {
				d.refreshSettings()
			}
		}},
		{Cmd: sel("sessionChanged:"), Fn: func(_ objc.ID, _ objc.SEL, n objc.ID) {
			name := goString(n.Send(sel("name")))
			if d := current(); d != nil {
				for _, s := range sessionNotifications {
					if s.name == name {
						d.q.Push(platform.SessionEvent{Change: s.change})
					}
				}
			}
		}},
	})
	if err != nil {
		return fmt.Errorf("cocoa: register MagoAppDelegate: %w", err)
	}

	_, err = objc.RegisterClass("MagoPasteboardProvider", objc.GetClass("NSObject"), protocols("NSPasteboardItemDataProvider"), nil, []objc.MethodDef{
		{Cmd: sel("pasteboard:item:provideDataForType:"), Fn: func(_ objc.ID, _ objc.SEL, _, item, typ objc.ID) {
			if d := current(); d != nil {
				d.provide(item, goString(typ))
			}
		}},
		{Cmd: sel("pasteboardFinishedWithDataProvider:"), Fn: func(objc.ID, objc.SEL, objc.ID) {}},
	})
	if err != nil {
		return fmt.Errorf("cocoa: register MagoPasteboardProvider: %w", err)
	}

	_, err = objc.RegisterClass("MagoView", objc.GetClass("NSView"),
		protocols("NSTextInputClient", "NSWindowDelegate", "NSDraggingDestination", "NSDraggingSource"), nil, viewMethods())
	if err != nil {
		return fmt.Errorf("cocoa: register MagoView: %w", err)
	}
	return nil
}

// protocols returns the protocols the runtime knows of the names.
func protocols(names ...string) []*objc.Protocol {
	var ps []*objc.Protocol
	for _, n := range names {
		if p := objc.GetProtocol(n); p != nil {
			ps = append(ps, p)
		}
	}
	return ps
}

// win returns the window of a view; nil once it is closed.
func win(self objc.ID) *Window {
	if d := current(); d != nil {
		return d.window(self)
	}
	return nil
}

func viewMethods() []objc.MethodDef {
	yes := func(objc.ID, objc.SEL) bool { return true }
	no := func(objc.ID, objc.SEL) bool { return false }
	event := func(name string, fn func(*Window, objc.ID)) objc.MethodDef {
		return objc.MethodDef{Cmd: sel(name), Fn: func(self objc.ID, _ objc.SEL, ev objc.ID) {
			if w := win(self); w != nil {
				fn(w, ev)
			}
		}}
	}
	note := func(name string, fn func(*Window)) objc.MethodDef {
		return event(name, func(w *Window, _ objc.ID) { fn(w) })
	}
	pointer := func(name string, kind platform.PointerKind) objc.MethodDef {
		return event(name, func(w *Window, ev objc.ID) { w.mouse(ev, kind) })
	}
	return []objc.MethodDef{
		// The view.
		{Cmd: sel("acceptsFirstResponder"), Fn: yes},
		{Cmd: sel("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("isOpaque"), Fn: yes},
		// Presses under a transparent title bar come to the view; the
		// application moves the window (StartMove).
		{Cmd: sel("mouseDownCanMoveWindow"), Fn: no},
		{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(objc.ID, objc.SEL) {
			if d := current(); d != nil {
				d.refreshSettings()
			}
		}},

		// Input.
		pointer("mouseDown:", platform.PointerPress),
		pointer("rightMouseDown:", platform.PointerPress),
		pointer("otherMouseDown:", platform.PointerPress),
		pointer("mouseUp:", platform.PointerRelease),
		pointer("rightMouseUp:", platform.PointerRelease),
		pointer("otherMouseUp:", platform.PointerRelease),
		pointer("mouseMoved:", platform.PointerMove),
		pointer("mouseDragged:", platform.PointerMove),
		pointer("rightMouseDragged:", platform.PointerMove),
		pointer("otherMouseDragged:", platform.PointerMove),
		event("mouseEntered:", func(w *Window, ev objc.ID) { w.crossing(ev, true) }),
		event("mouseExited:", func(w *Window, ev objc.ID) { w.crossing(ev, false) }),
		event("cursorUpdate:", func(w *Window, _ objc.ID) { w.applyCursor() }),
		event("scrollWheel:", (*Window).scroll),
		event("magnifyWithEvent:", func(w *Window, ev objc.ID) { w.gesture(ev, true) }),
		event("rotateWithEvent:", func(w *Window, ev objc.ID) { w.gesture(ev, false) }),
		event("keyDown:", (*Window).keyDown),
		event("keyUp:", (*Window).keyUp),
		event("flagsChanged:", (*Window).flagsChanged),

		// NSTextInputClient.
		{Cmd: sel("insertText:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, str objc.ID, _ _NSRange) {
			if w := win(self); w != nil {
				w.insertText(str)
			}
		}},
		{Cmd: sel("setMarkedText:selectedRange:replacementRange:"), Fn: func(self objc.ID, _ objc.SEL, str objc.ID, selected, _ _NSRange) {
			if w := win(self); w != nil {
				w.setMarkedText(str, selected)
			}
		}},
		{Cmd: sel("unmarkText"), Fn: func(self objc.ID, _ objc.SEL) {
			if w := win(self); w != nil {
				w.unmarkText()
			}
		}},
		{Cmd: sel("hasMarkedText"), Fn: func(self objc.ID, _ objc.SEL) bool {
			w := win(self)
			return w != nil && w.marked != ""
		}},
		{Cmd: sel("markedRange"), Fn: func(self objc.ID, _ objc.SEL) _NSRange {
			if w := win(self); w != nil {
				return w.markedRange()
			}
			return _NSRange{nsNotFound, 0}
		}},
		{Cmd: sel("selectedRange"), Fn: func(self objc.ID, _ objc.SEL) _NSRange {
			if w := win(self); w != nil {
				return w.selectedRange()
			}
			return _NSRange{nsNotFound, 0}
		}},
		{Cmd: sel("validAttributesForMarkedText"), Fn: func(objc.ID, objc.SEL) objc.ID { return nsArray() }},
		{Cmd: sel("attributedSubstringForProposedRange:actualRange:"), Fn: func(objc.ID, objc.SEL, _NSRange, uintptr) objc.ID {
			return 0
		}},
		{Cmd: sel("characterIndexForPoint:"), Fn: func(objc.ID, objc.SEL, CGPoint) uint { return nsNotFound }},
		{Cmd: sel("firstRectForCharacterRange:actualRange:"), Fn: func(self objc.ID, _ objc.SEL, _ _NSRange, _ uintptr) CGRect {
			if w := win(self); w != nil {
				return w.caretOnScreen()
			}
			return CGRect{}
		}},
		// Keys already went to the application as KeyEvents: Enter,
		// Backspace and the arrows do nothing more here (and no beep).
		{Cmd: sel("doCommandBySelector:"), Fn: func(objc.ID, objc.SEL, objc.SEL) {}},

		// NSWindowDelegate.
		{Cmd: sel("windowShouldClose:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) bool {
			if w := win(self); w != nil {
				w.d.q.Push(platform.CloseRequestEvent{Window: w})
			}
			return false // the application closes it
		}},
		note("windowDidResize:", (*Window).resized),
		note("windowWillStartLiveResize:", func(w *Window) { w.liveResize = true }),
		note("windowDidEndLiveResize:", func(w *Window) { w.liveResize = false; w.resized() }),
		note("windowDidChangeBackingProperties:", func(w *Window) { w.configure() }),
		note("windowDidEnterFullScreen:", func(w *Window) { w.configure() }),
		note("windowDidExitFullScreen:", func(w *Window) { w.configure() }),
		note("windowDidMiniaturize:", func(w *Window) { w.configure() }),
		note("windowDidDeminiaturize:", func(w *Window) { w.configure(); w.d.wakeFrames() }),
		note("windowDidChangeScreen:", func(w *Window) {
			w.d.mu.Lock()
			w.d.refresh = refreshInterval()
			w.d.mu.Unlock()
			w.configure()
		}),
		note("windowDidBecomeKey:", func(w *Window) { w.focused(true) }),
		note("windowDidResignKey:", func(w *Window) { w.focused(false) }),

		// NSDraggingDestination.
		{Cmd: sel("draggingEntered:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) uint {
			if w := win(self); w != nil {
				return w.dragOver(info, platform.DragEnter)
			}
			return dragOpNone
		}},
		{Cmd: sel("draggingUpdated:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) uint {
			if w := win(self); w != nil {
				return w.dragOver(info, platform.DragMove)
			}
			return dragOpNone
		}},
		event("draggingExited:", func(w *Window, info objc.ID) { w.dragOver(info, platform.DragLeave) }),
		{Cmd: sel("prepareForDragOperation:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: sel("performDragOperation:"), Fn: func(self objc.ID, _ objc.SEL, info objc.ID) bool {
			w := win(self)
			return w != nil && w.drop(info)
		}},

		// NSDraggingSource.
		{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ int) uint {
			if w := win(self); w != nil {
				return dragOps(w.dragActions)
			}
			return dragOpNone
		}},
		{Cmd: sel("draggingSession:endedAtPoint:operation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ CGPoint, op uint) {
			if w := win(self); w != nil {
				w.dragEnded(op)
			}
		}},
	}
}
