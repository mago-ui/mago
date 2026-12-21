// Package secret keeps passwords, tokens and keys in the system's secret
// store, not in the application's files: the Secret Service on Linux and
// other Unix systems (GNOME Keyring, KWallet, KeePassXC), the Credential
// Manager on Windows and the Keychain on macOS.
//
// A secret is found by a service, the application or the server it is
// for, and an account on it:
//
//	err := secret.Set("mago-rdp", "admin@10.0.0.5", []byte(password))
//	pw, err := secret.Get("mago-rdp", "admin@10.0.0.5")
//
// The store may ask the user to unlock it, so the calls can block for as
// long as the user takes: call them away from the UI goroutine (ui.Go).
// Where there is no store (a Linux session without a Secret Service, a
// locked-down account) the calls return an error that wraps
// ErrUnavailable; Available reports that up front, so an application
// can warn with a banner and keep secrets for the session only.
//
// Items are stored as other libraries store them, so they can share
// them: attributes «service» and «username» in the Secret Service, the
// target «service:account» in the Credential Manager, a generic password
// in the Keychain.
package secret

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is returned when the store has no such secret.
	ErrNotFound = errors.New("secret: not found")
	// ErrUnavailable is wrapped by errors from a system without a secret
	// store or one that cannot be reached.
	ErrUnavailable = errors.New("secret: the system secret store is unavailable")
	// ErrCanceled is returned when the user dismissed the store's prompt
	// to unlock it.
	ErrCanceled = errors.New("secret: the user dismissed the prompt")
)

// Set stores a secret, replacing the one stored for the same service
// and account.
func Set(service, account string, secret []byte) error {
	if err := check(service, account); err != nil {
		return err
	}
	return set(service, account, secret)
}

// Get returns a stored secret, or ErrNotFound.
func Get(service, account string) ([]byte, error) {
	if err := check(service, account); err != nil {
		return nil, err
	}
	return get(service, account)
}

// Delete removes a stored secret; it returns ErrNotFound when there is
// none.
func Delete(service, account string) error {
	if err := check(service, account); err != nil {
		return err
	}
	return del(service, account)
}

// Available reports whether the system has a secret store the
// application can reach: nil, or an error that wraps ErrUnavailable.
func Available() error { return available() }

func check(service, account string) error {
	if service == "" {
		return errors.New("secret: empty service")
	}
	if account == "" {
		return errors.New("secret: empty account")
	}
	return nil
}

func unavailable(err error) error {
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}

// label names an item in the store's own window.
func label(service, account string) string { return service + " (" + account + ")" }
