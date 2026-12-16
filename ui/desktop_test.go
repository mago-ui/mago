package ui

import (
	"errors"
	"testing"
	"time"
)

type fakeDesktop struct{ asked []OpenOptions }

func (f *fakeDesktop) OpenFiles(o OpenOptions) ([]string, error) {
	f.asked = append(f.asked, o)
	return []string{"/home/u/id_ed25519"}, nil
}
func (f *fakeDesktop) SaveFile(SaveOptions) (string, error) { return "/tmp/x", nil }
func (f *fakeDesktop) OpenURI(string) error                 { return nil }

// waitUpdates runs the queued updates once there are any.
func waitUpdates(t *testing.T) {
	t.Helper()
	for range 500 {
		if pendingUpdates() {
			runUpdates()
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("no update came")
}

func TestDesktop(t *testing.T) {
	defer SetDesktop(nil)
	SetDesktop(nil)
	if err := OpenURI("https://example.org"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("OpenURI without a desktop: %v", err)
	}
	var gotErr error
	ChooseSaveFile(SaveOptions{}, func(_ string, err error) { gotErr = err })
	waitUpdates(t)
	if !errors.Is(gotErr, errors.ErrUnsupported) {
		t.Errorf("ChooseSaveFile without a desktop: %v", gotErr)
	}

	f := &fakeDesktop{}
	SetDesktop(f)
	var paths []string
	ChooseFiles(OpenOptions{Title: "Ключ"}, func(p []string, err error) { paths = p })
	if paths != nil {
		t.Fatal("done ran before the UI goroutine's turn")
	}
	waitUpdates(t)
	if len(paths) != 1 || paths[0] != "/home/u/id_ed25519" || f.asked[0].Title != "Ключ" {
		t.Errorf("paths %q, asked %+v", paths, f.asked)
	}
}
