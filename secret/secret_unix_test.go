//go:build unix && !darwin

package secret

import (
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

// fakeService is a Secret Service on its own connection to the session
// bus: an empty store whose collection starts locked, and whose unlock,
// collection and delete go through a prompt the user may dismiss.
type fakeService struct {
	t        *testing.T
	conn     *dbus.Conn
	mu       sync.Mutex
	items    map[dbus.ObjectPath]*fakeItem
	prompts  map[dbus.ObjectPath]*fakePrompt
	n        int
	locked   bool
	noColl   bool // no default collection yet
	dismiss  bool // the user dismisses prompts
	shown    int  // prompts shown
	sessions map[dbus.ObjectPath]bool
}

type fakeItem struct {
	label string
	attrs map[string]string
	value []byte
}

type fakePrompt struct {
	result dbus.Variant
	then   func()
}

const (
	fakeColl     = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
	fakeSessions = dbus.ObjectPath("/org/freedesktop/secrets/session")
	fakePrompts  = dbus.ObjectPath("/org/freedesktop/secrets/prompt")
	fakeItems    = dbus.ObjectPath("/org/freedesktop/secrets/item")
)

// newFake exports every object up front: sessions, prompts and items are
// subtrees that find their object by the call's path.
func newFake(t *testing.T) *fakeService {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Skip("no session bus:", err)
	}
	f := &fakeService{t: t, conn: conn, items: map[dbus.ObjectPath]*fakeItem{},
		prompts: map[dbus.ObjectPath]*fakePrompt{}, locked: true, sessions: map[dbus.ObjectPath]bool{}}
	for _, e := range []struct {
		v       any
		path    dbus.ObjectPath
		iface   string
		subtree bool
	}{
		{f, ssPath, ssService, false},
		{fakeCollection{f}, fakeColl, ssCollection, false},
		{fakeSession{f}, fakeSessions, "org.freedesktop.Secret.Session", true},
		{fakePromptObj{f}, fakePrompts, ssPrompt, true},
		{fakeItemObj{f}, fakeItems, ssItem, true},
	} {
		if e.subtree {
			err = conn.ExportSubtree(e.v, e.path, e.iface)
		} else {
			err = conn.Export(e.v, e.path, e.iface)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	old := ssDest
	ssDest = conn.Names()[0]
	t.Cleanup(func() { ssDest = old; _ = conn.Close() })
	return f
}

func pathOf(m dbus.Message) dbus.ObjectPath {
	p, _ := m.Headers[dbus.FieldPath].Value().(dbus.ObjectPath)
	return p
}

// with runs f with the service's state locked: the test reads it so.
func (f *fakeService) with(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *fakeService) next(dir dbus.ObjectPath) dbus.ObjectPath {
	f.n++
	return dbus.ObjectPath(fmt.Sprintf("%s/o%d", dir, f.n))
}

func (f *fakeService) OpenSession(algo string, _ dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	if algo != "plain" {
		return dbus.Variant{}, "", dbus.NewError("org.freedesktop.DBus.Error.NotSupported", nil)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.next(fakeSessions)
	f.sessions[p] = true
	return dbus.MakeVariant(""), p, nil
}

type fakeSession struct{ f *fakeService }

func (s fakeSession) Close(m dbus.Message) *dbus.Error {
	s.f.with(func() { delete(s.f.sessions, pathOf(m)) })
	return nil
}

func (f *fakeService) ReadAlias(name string) (dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name != "default" || f.noColl {
		return noPrompt, nil
	}
	return fakeColl, nil
}

func (f *fakeService) CreateCollection(_ map[string]dbus.Variant, alias string) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	return noPrompt, f.newPrompt(dbus.MakeVariant(fakeColl), func() { f.noColl, f.locked = false, false }), nil
}

func (f *fakeService) SearchItems(attrs map[string]string) ([]dbus.ObjectPath, []dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []dbus.ObjectPath
	for p, it := range f.items {
		match := true
		for k, v := range attrs {
			match = match && it.attrs[k] == v
		}
		if match {
			found = append(found, p)
		}
	}
	if f.locked {
		return nil, found, nil
	}
	return found, nil, nil
}

func (f *fakeService) Unlock(paths []dbus.ObjectPath) ([]dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	f.mu.Lock()
	locked := f.locked
	f.mu.Unlock()
	if !locked {
		return paths, noPrompt, nil
	}
	return nil, f.newPrompt(dbus.MakeVariant(paths), func() { f.locked = false }), nil
}

func (f *fakeService) newPrompt(result dbus.Variant, then func()) dbus.ObjectPath {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.next(fakePrompts)
	f.prompts[p] = &fakePrompt{result: result, then: then}
	return p
}

type fakePromptObj struct{ f *fakeService }

// Prompt answers after the call returns, as a real prompt does once the
// user closes its window.
func (o fakePromptObj) Prompt(m dbus.Message, _ string) *dbus.Error {
	f, path := o.f, pathOf(m)
	f.mu.Lock()
	p := f.prompts[path]
	f.mu.Unlock()
	if p == nil {
		return dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", nil)
	}
	go func() {
		f.mu.Lock()
		f.shown++
		dismiss := f.dismiss
		if !dismiss {
			p.then()
		}
		delete(f.prompts, path)
		f.mu.Unlock()
		_ = f.conn.Emit(path, ssPrompt+".Completed", dismiss, p.result)
	}()
	return nil
}

type fakeCollection struct{ f *fakeService }

func (c fakeCollection) CreateItem(props map[string]dbus.Variant, s ssSecret, replace bool) (dbus.ObjectPath, dbus.ObjectPath, *dbus.Error) {
	f := c.f
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.locked {
		return "", "", dbus.NewError("org.freedesktop.Secret.Error.IsLocked", nil)
	}
	if !f.sessions[s.Session] {
		return "", "", dbus.NewError("org.freedesktop.Secret.Error.NoSession", nil)
	}
	attrs, _ := props[ssItem+".Attributes"].Value().(map[string]string)
	lbl, _ := props[ssItem+".Label"].Value().(string)
	if replace {
		for p, it := range f.items {
			if maps.Equal(it.attrs, attrs) {
				it.value, it.label = s.Value, lbl
				return p, noPrompt, nil
			}
		}
	}
	p := f.next(fakeItems)
	f.items[p] = &fakeItem{label: lbl, attrs: attrs, value: s.Value}
	return p, noPrompt, nil
}

type fakeItemObj struct{ f *fakeService }

func (o fakeItemObj) GetSecret(m dbus.Message, session dbus.ObjectPath) (ssSecret, *dbus.Error) {
	f := o.f
	f.mu.Lock()
	defer f.mu.Unlock()
	it := f.items[pathOf(m)]
	switch {
	case it == nil:
		return ssSecret{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownObject", nil)
	case f.locked:
		return ssSecret{}, dbus.NewError("org.freedesktop.Secret.Error.IsLocked", nil)
	}
	return ssSecret{Session: session, Value: it.value, ContentType: "text/plain"}, nil
}

func (o fakeItemObj) Delete(m dbus.Message) (dbus.ObjectPath, *dbus.Error) {
	f, path := o.f, pathOf(m)
	return f.newPrompt(dbus.MakeVariant(""), func() { delete(f.items, path) }), nil
}

func TestSecretService(t *testing.T) {
	f := newFake(t)
	f.with(func() { f.noColl = true })
	if err := Available(); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("mago-test", "admin"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty store: %v", err)
	}
	// The first Set makes the default collection, through a prompt.
	if err := Set("mago-test", "admin", []byte("пароль 1")); err != nil {
		t.Fatal(err)
	}
	if err := Set("mago-test", "admin", []byte("пароль 2")); err != nil {
		t.Fatal(err)
	}
	if err := Set("mago-test", "guest", []byte{}); err != nil {
		t.Fatal(err)
	}
	f.with(func() {
		if len(f.items) != 2 {
			t.Errorf("%d items, want the replaced one and another", len(f.items))
		}
		for _, it := range f.items {
			if it.attrs["service"] != "mago-test" || it.label == "" {
				t.Errorf("item %q %v", it.label, it.attrs)
			}
		}
	})
	got, err := Get("mago-test", "admin")
	if err != nil || string(got) != "пароль 2" {
		t.Fatalf("Get: %q %v", got, err)
	}
	if got, err := Get("mago-test", "guest"); err != nil || len(got) != 0 {
		t.Errorf("empty secret: %q %v", got, err)
	}

	// A locked store prompts to unlock; a dismissed prompt fails the call.
	f.with(func() { f.locked, f.dismiss = true, true })
	if _, err := Get("mago-test", "admin"); !errors.Is(err, ErrCanceled) {
		t.Errorf("dismissed unlock: %v", err)
	}
	var before, after int
	f.with(func() { f.dismiss, before = false, f.shown })
	got, err = Get("mago-test", "admin")
	f.with(func() { after = f.shown })
	if err != nil || string(got) != "пароль 2" || after != before+1 {
		t.Errorf("after unlock: %q %v, %d prompts", got, err, after-before)
	}

	if err := Delete("mago-test", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("mago-test", "admin"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after Delete: %v", err)
	}
	if err := Delete("mago-test", "admin"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Delete: %v", err)
	}
	f.with(func() {
		if len(f.sessions) != 0 {
			t.Errorf("%d sessions left open", len(f.sessions))
		}
	})
	if err := Set("", "a", nil); err == nil {
		t.Error("empty service accepted")
	}
}

func TestSecretServiceMissing(t *testing.T) {
	newFake(t)
	ssDest = "org.mago.NoSuchSecretService"
	if err := Available(); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Available: %v", err)
	}
	if _, err := Get("mago-test", "admin"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Get: %v", err)
	}
}
