//go:build unix && !darwin

package secret

import (
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"
)

// The Secret Service API, freedesktop.org, version 0.2.
const (
	ssPath       = dbus.ObjectPath("/org/freedesktop/secrets")
	ssService    = "org.freedesktop.Secret.Service"
	ssCollection = "org.freedesktop.Secret.Collection"
	ssItem       = "org.freedesktop.Secret.Item"
	ssPrompt     = "org.freedesktop.Secret.Prompt"
	noPrompt     = dbus.ObjectPath("/")
)

// ssDest is the bus name of the Secret Service; tests point it at a fake.
var ssDest = "org.freedesktop.secrets"

// ssSecret is the Secret structure of the API.
type ssSecret struct {
	Session     dbus.ObjectPath
	Params      []byte
	Value       []byte
	ContentType string
}

// ssConn is a connection with an open session. Secrets travel the
// session bus as they are (the «plain» algorithm): only processes of the
// same user can read that bus, and they can read the store anyway.
type ssConn struct {
	conn    *dbus.Conn
	session dbus.ObjectPath
	sig     chan *dbus.Signal
}

func connect() (*ssConn, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, unavailable(err)
	}
	c := &ssConn{conn: conn}
	var out dbus.Variant
	err = c.service().Call(ssService+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&out, &c.session)
	if err != nil {
		_ = conn.Close()
		return nil, unavailable(err)
	}
	return c, nil
}

func (c *ssConn) close() {
	_ = c.conn.Object(ssDest, c.session).Call("org.freedesktop.Secret.Session.Close", 0).Err
	_ = c.conn.Close()
}

func (c *ssConn) service() dbus.BusObject { return c.conn.Object(ssDest, ssPath) }

// prompt shows a prompt the service asked for and waits for the user. It
// returns the prompt's result.
func (c *ssConn) prompt(p dbus.ObjectPath) (dbus.Variant, error) {
	if p == noPrompt || p == "" {
		return dbus.Variant{}, nil
	}
	if c.sig == nil {
		c.sig = make(chan *dbus.Signal, 8)
		c.conn.Signal(c.sig)
	}
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(p), dbus.WithMatchInterface(ssPrompt), dbus.WithMatchMember("Completed")}
	if err := c.conn.AddMatchSignal(match...); err != nil {
		return dbus.Variant{}, err
	}
	defer func() { _ = c.conn.RemoveMatchSignal(match...) }()
	if err := c.conn.Object(ssDest, p).Call(ssPrompt+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, err
	}
	for s := range c.sig {
		if s.Path != p || s.Name != ssPrompt+".Completed" || len(s.Body) < 2 {
			continue
		}
		if dismissed, _ := s.Body[0].(bool); dismissed {
			return dbus.Variant{}, ErrCanceled
		}
		v, _ := s.Body[1].(dbus.Variant)
		return v, nil
	}
	return dbus.Variant{}, errors.New("secret: the connection closed during a prompt")
}

// unlock unlocks objects, prompting if the service asks to.
func (c *ssConn) unlock(paths []dbus.ObjectPath) error {
	var done []dbus.ObjectPath
	var p dbus.ObjectPath
	if err := c.service().Call(ssService+".Unlock", 0, paths).Store(&done, &p); err != nil {
		return err
	}
	_, err := c.prompt(p)
	return err
}

// collection returns the default collection, creating it if there is
// none (a new keyring asks the user for a password).
func (c *ssConn) collection() (dbus.ObjectPath, error) {
	var coll dbus.ObjectPath
	if err := c.service().Call(ssService+".ReadAlias", 0, "default").Store(&coll); err != nil {
		return "", err
	}
	if coll != noPrompt {
		return coll, nil
	}
	props := map[string]dbus.Variant{ssCollection + ".Label": dbus.MakeVariant("Default keyring")}
	var p dbus.ObjectPath
	if err := c.service().Call(ssService+".CreateCollection", 0, props, "default").Store(&coll, &p); err != nil {
		return "", err
	}
	if p != noPrompt {
		v, err := c.prompt(p)
		if err != nil {
			return "", err
		}
		coll, _ = v.Value().(dbus.ObjectPath)
	}
	if coll == "" || coll == noPrompt {
		return "", errors.New("secret: the service made no collection")
	}
	return coll, nil
}

func attributes(service, account string) map[string]string {
	return map[string]string{"service": service, "username": account}
}

// find returns the items of a service and account, unlocked.
func (c *ssConn) find(service, account string) ([]dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath
	if err := c.service().Call(ssService+".SearchItems", 0, attributes(service, account)).Store(&unlocked, &locked); err != nil {
		return nil, err
	}
	if len(locked) > 0 {
		if err := c.unlock(locked); err != nil {
			return nil, err
		}
		unlocked = append(unlocked, locked...)
	}
	return unlocked, nil
}

func withConn[T any](f func(*ssConn) (T, error)) (T, error) {
	c, err := connect()
	if err != nil {
		var zero T
		return zero, err
	}
	defer c.close()
	return f(c)
}

func set(service, account string, secret []byte) error {
	_, err := withConn(func(c *ssConn) (struct{}, error) {
		coll, err := c.collection()
		if err != nil {
			return struct{}{}, err
		}
		if err := c.unlock([]dbus.ObjectPath{coll}); err != nil {
			return struct{}{}, err
		}
		props := map[string]dbus.Variant{
			ssItem + ".Label":      dbus.MakeVariant(label(service, account)),
			ssItem + ".Attributes": dbus.MakeVariant(attributes(service, account)),
		}
		s := ssSecret{Session: c.session, Value: secret, ContentType: "text/plain"}
		var item, p dbus.ObjectPath
		if err := c.conn.Object(ssDest, coll).Call(ssCollection+".CreateItem", 0, props, s, true).Store(&item, &p); err != nil {
			return struct{}{}, fmt.Errorf("secret: %w", err)
		}
		_, err = c.prompt(p)
		return struct{}{}, err
	})
	return err
}

func get(service, account string) ([]byte, error) {
	return withConn(func(c *ssConn) ([]byte, error) {
		items, err := c.find(service, account)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, ErrNotFound
		}
		var s ssSecret
		if err := c.conn.Object(ssDest, items[0]).Call(ssItem+".GetSecret", 0, c.session).Store(&s); err != nil {
			return nil, fmt.Errorf("secret: %w", err)
		}
		return s.Value, nil
	})
}

func del(service, account string) error {
	_, err := withConn(func(c *ssConn) (struct{}, error) {
		items, err := c.find(service, account)
		if err != nil {
			return struct{}{}, err
		}
		if len(items) == 0 {
			return struct{}{}, ErrNotFound
		}
		for _, it := range items {
			var p dbus.ObjectPath
			if err := c.conn.Object(ssDest, it).Call(ssItem+".Delete", 0).Store(&p); err != nil {
				return struct{}{}, fmt.Errorf("secret: %w", err)
			}
			if _, err := c.prompt(p); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

func available() error {
	c, err := connect()
	if err != nil {
		return err
	}
	c.close()
	return nil
}
