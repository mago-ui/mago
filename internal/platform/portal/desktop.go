package portal

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"sync/atomic"

	"github.com/godbus/dbus/v5"

	"github.com/mago-ui/mago/internal/platform"
)

// Desktop shows the portal's file chooser and opens links, on the session
// bus: the system's own dialogs, in and out of sandboxes. Message
// dialogs are not a portal; the application draws them.
type Desktop struct {
	conn *dbus.Conn
}

// NewDesktop connects to the session bus.
func NewDesktop() (*Desktop, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	return &Desktop{conn: conn}, nil
}

// Close disconnects.
func (d *Desktop) Close() error { return d.conn.Close() }

var tokens atomic.Uint64

// request calls a portal method that answers with a Request: it waits
// for the Response and returns its results, or nil if the user canceled.
// The signal is subscribed before the call, at the path the handle_token
// gives, so a fast answer is not lost.
func (d *Desktop) request(method string, args []any, opts map[string]dbus.Variant) (map[string]dbus.Variant, error) {
	token := fmt.Sprintf("mago%d", tokens.Add(1))
	opts["handle_token"] = dbus.MakeVariant(token)
	sender := strings.ReplaceAll(strings.TrimPrefix(d.conn.Names()[0], ":"), ".", "_")
	handle := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)

	match := []dbus.MatchOption{dbus.WithMatchObjectPath(handle),
		dbus.WithMatchInterface("org.freedesktop.portal.Request"), dbus.WithMatchMember("Response")}
	if err := d.conn.AddMatchSignal(match...); err != nil {
		return nil, err
	}
	defer func() { _ = d.conn.RemoveMatchSignal(match...) }()
	sig := make(chan *dbus.Signal, 4)
	d.conn.Signal(sig)
	defer d.conn.RemoveSignal(sig)

	var got dbus.ObjectPath
	if err := d.conn.Object(dest, path).Call(method, 0, append(args, opts)...).Store(&got); err != nil {
		return nil, err
	}
	for s := range sig {
		if s.Path != got || s.Name != "org.freedesktop.portal.Request.Response" || len(s.Body) < 2 {
			continue
		}
		code, _ := s.Body[0].(uint32)
		results, _ := s.Body[1].(map[string]dbus.Variant)
		switch code {
		case 0:
			return results, nil
		case 1: // canceled
			return nil, nil
		default:
			return nil, errors.New("portal: the dialog failed")
		}
	}
	return nil, errors.New("portal: the bus closed")
}

// globPattern and fileFilter are the portal's (us) and (sa(us)):
// godbus sends structs as D-Bus structs.
type globPattern struct {
	Kind uint32 // 0: a glob, 1: a MIME type
	Glob string
}

type fileFilter struct {
	Name     string
	Patterns []globPattern
}

// filters turns file filters into the portal's a(sa(us)).
func filters(fs []platform.FileFilter) []fileFilter {
	var out []fileFilter
	for _, f := range fs {
		ff := fileFilter{Name: f.Name}
		for _, p := range f.Patterns {
			ff.Patterns = append(ff.Patterns, globPattern{0, p})
		}
		out = append(out, ff)
	}
	return out
}

// folder is a directory as the portal takes it: bytes ending in NUL.
func folder(dir string) dbus.Variant { return dbus.MakeVariant(append([]byte(dir), 0)) }

// OpenFiles implements platform.Dialogs.
func (d *Desktop) OpenFiles(o platform.OpenOptions) ([]string, error) {
	opts := map[string]dbus.Variant{
		"modal":     dbus.MakeVariant(true),
		"multiple":  dbus.MakeVariant(o.Multiple),
		"directory": dbus.MakeVariant(o.Folders),
	}
	if fs := filters(o.Filters); len(fs) > 0 {
		opts["filters"] = dbus.MakeVariant(fs)
	}
	if o.Dir != "" {
		opts["current_folder"] = folder(o.Dir)
	}
	res, err := d.request("org.freedesktop.portal.FileChooser.OpenFile", []any{"", o.Title}, opts)
	if err != nil || res == nil {
		return nil, err
	}
	return paths(res)
}

// SaveFile implements platform.Dialogs.
func (d *Desktop) SaveFile(o platform.SaveOptions) (string, error) {
	opts := map[string]dbus.Variant{"modal": dbus.MakeVariant(true)}
	if fs := filters(o.Filters); len(fs) > 0 {
		opts["filters"] = dbus.MakeVariant(fs)
	}
	if o.Dir != "" {
		opts["current_folder"] = folder(o.Dir)
	}
	if o.Name != "" {
		opts["current_name"] = dbus.MakeVariant(o.Name)
	}
	res, err := d.request("org.freedesktop.portal.FileChooser.SaveFile", []any{"", o.Title}, opts)
	if err != nil || res == nil {
		return "", err
	}
	ps, err := paths(res)
	if err != nil || len(ps) == 0 {
		return "", err
	}
	return ps[0], nil
}

// Message implements platform.Dialogs: there is no portal for it.
func (d *Desktop) Message(platform.MessageOptions) (int, error) { return -1, errors.ErrUnsupported }

// paths reads the file:// URIs of a FileChooser answer.
func paths(res map[string]dbus.Variant) ([]string, error) {
	v, ok := res["uris"]
	if !ok {
		return nil, nil
	}
	uris, _ := v.Value().([]string)
	var out []string
	for _, s := range uris {
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "file" {
			return nil, fmt.Errorf("portal: not a file: %q", s)
		}
		out = append(out, u.Path)
	}
	return out, nil
}

// OpenURI opens a link in the application the user chose for it: a web
// page in the browser, mailto: in the mail client. The portal asks
// nothing for http(s); without a portal it runs xdg-open.
func (d *Desktop) OpenURI(uri string) error {
	if d != nil {
		opts := map[string]dbus.Variant{"handle_token": dbus.MakeVariant(fmt.Sprintf("mago%d", tokens.Add(1)))}
		var handle dbus.ObjectPath
		err := d.conn.Object(dest, path).Call("org.freedesktop.portal.OpenURI.OpenURI", 0, "", uri, opts).Store(&handle)
		if err == nil {
			return nil
		}
	}
	return XDGOpen(uri)
}

// XDGOpen opens uri with xdg-open, without waiting for it.
func XDGOpen(uri string) error {
	cmd := exec.Command("xdg-open", uri)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
