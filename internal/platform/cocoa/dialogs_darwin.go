package cocoa

import (
	"github.com/ebitengine/purego/objc"

	"github.com/mago-ui/mago/internal/platform"
)

// dialogs are NSOpenPanel, NSSavePanel and NSAlert, run modally on the
// main thread.
type dialogs struct{ d *Driver }

const modalOK = 1 // NSModalResponseOK

// setup applies what open and save panels share.
func setupPanel(p objc.ID, title, dir string, filters []platform.FileFilter) {
	if title != "" {
		p.Send(sel("setTitle:"), nsString(title))
		p.Send(sel("setMessage:"), nsString(title)) // panels show no title bar
	}
	if dir != "" {
		p.Send(sel("setDirectoryURL:"), class("NSURL").Send(sel("fileURLWithPath:isDirectory:"), nsString(dir), true))
	}
	if exts := extensions(filters); exts != nil {
		var names []objc.ID
		for _, e := range exts {
			names = append(names, nsString(e))
		}
		p.Send(sel("setAllowedFileTypes:"), nsArray(names...))
	}
}

// OpenFiles implements platform.Dialogs.
func (g dialogs) OpenFiles(o platform.OpenOptions) ([]string, error) {
	var paths []string
	err := g.d.call(func() {
		p := class("NSOpenPanel").Send(sel("openPanel"))
		p.Send(sel("setCanChooseFiles:"), !o.Folders)
		p.Send(sel("setCanChooseDirectories:"), o.Folders)
		p.Send(sel("setAllowsMultipleSelection:"), o.Multiple)
		p.Send(sel("setCanCreateDirectories:"), o.Folders)
		var filters []platform.FileFilter
		if !o.Folders {
			filters = o.Filters
		}
		setupPanel(p, o.Title, o.Dir, filters)
		if objc.Send[int](p, sel("runModal")) != modalOK {
			return
		}
		each(p.Send(sel("URLs")), func(u objc.ID) {
			if s := goString(u.Send(sel("path"))); s != "" {
				paths = append(paths, s)
			}
		})
	})
	return paths, err
}

// SaveFile implements platform.Dialogs.
func (g dialogs) SaveFile(o platform.SaveOptions) (string, error) {
	var path string
	err := g.d.call(func() {
		p := class("NSSavePanel").Send(sel("savePanel"))
		p.Send(sel("setCanCreateDirectories:"), true)
		if o.Name != "" {
			p.Send(sel("setNameFieldStringValue:"), nsString(o.Name))
		}
		setupPanel(p, o.Title, o.Dir, o.Filters)
		if objc.Send[int](p, sel("runModal")) == modalOK {
			path = goString(p.Send(sel("URL")).Send(sel("path")))
		}
	})
	return path, err
}

// Message implements platform.Dialogs. The title is the alert's bold
// message and the text its details.
func (g dialogs) Message(o platform.MessageOptions) (int, error) {
	pressed := -1
	err := g.d.call(func() {
		a := newObject("NSAlert")
		defer release(a)
		style := 1 // NSAlertStyleInformational
		switch o.Kind {
		case platform.MessageWarning:
			style = 0 // NSAlertStyleWarning
		case platform.MessageError:
			style = 2 // NSAlertStyleCritical
		}
		a.Send(sel("setAlertStyle:"), uint(style))
		title, text := o.Title, o.Text
		if title == "" {
			title, text = text, ""
		}
		a.Send(sel("setMessageText:"), nsString(title))
		a.Send(sel("setInformativeText:"), nsString(text))
		buttons := o.Buttons
		if len(buttons) == 0 {
			buttons = []string{"OK"}
		}
		for _, b := range buttons {
			a.Send(sel("addButtonWithTitle:"), nsString(b))
		}
		r := objc.Send[int](a, sel("runModal")) - 1000 // NSAlertFirstButtonReturn
		if r >= 0 && r < len(buttons) {
			pressed = r
		}
	})
	return pressed, err
}
