package ui

import (
	"errors"
	"sync"

	"github.com/mago-ui/mago/internal/platform"
)

// File dialog options.
type (
	// OpenOptions configure ChooseFiles: a title, the folder to start in,
	// file type filters, more than one file, or folders instead of files.
	OpenOptions = platform.OpenOptions
	// SaveOptions configure ChooseSaveFile; Name is the suggested name.
	SaveOptions = platform.SaveOptions
	// FileFilter is one entry of a dialog's file type list: "Ключи",
	// "*.pem", "*.key".
	FileFilter = platform.FileFilter
)

// Desktop is what the system does for the application outside its
// windows: its file chooser and opening links. app.Run sets the
// system's; tests set their own with SetDesktop.
type Desktop interface {
	OpenFiles(OpenOptions) ([]string, error)
	SaveFile(SaveOptions) (string, error)
	OpenURI(string) error
}

var desktop struct {
	sync.Mutex
	d Desktop
}

// SetDesktop sets the desktop ChooseFiles, ChooseSaveFile and OpenURI
// use; nil leaves them unsupported.
func SetDesktop(d Desktop) {
	desktop.Lock()
	desktop.d = d
	desktop.Unlock()
}

func currentDesktop() Desktop {
	desktop.Lock()
	defer desktop.Unlock()
	return desktop.d
}

// ChooseFiles shows the system's file chooser and returns at once; done
// runs on the UI goroutine with the chosen paths, none if the user
// canceled, and the window rebuilds. err is errors.ErrUnsupported where
// the system has no chooser.
func ChooseFiles(o OpenOptions, done func(paths []string, err error)) {
	d := currentDesktop()
	go func() {
		var paths []string
		err := errors.ErrUnsupported
		if d != nil {
			paths, err = d.OpenFiles(o)
		}
		Update(func() { done(paths, err) })
	}()
}

// ChooseSaveFile shows the system's dialog for a file to save and
// returns at once; done runs on the UI goroutine with the path, "" if the
// user canceled.
func ChooseSaveFile(o SaveOptions, done func(path string, err error)) {
	d := currentDesktop()
	go func() {
		var path string
		err := errors.ErrUnsupported
		if d != nil {
			path, err = d.SaveFile(o)
		}
		Update(func() { done(path, err) })
	}()
}

// OpenURI opens a link in the application the user chose for it: a web
// page in the browser, mailto: in the mail client, a file:// folder in
// the file manager.
func OpenURI(uri string) error {
	if d := currentDesktop(); d != nil {
		return d.OpenURI(uri)
	}
	return errors.ErrUnsupported
}
