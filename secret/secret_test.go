package secret

import (
	"errors"
	"os"
	"testing"
)

// The system's own store, with MAGO_SECRET_LIVE=1: the Secret Service,
// the Credential Manager or the Keychain. It may ask to unlock it.
func TestLive(t *testing.T) {
	if os.Getenv("MAGO_SECRET_LIVE") == "" {
		t.Skip("set MAGO_SECRET_LIVE=1 to use the system's store")
	}
	if err := Available(); err != nil {
		t.Fatal(err)
	}
	const svc, acc = "mago-secret-test", "live"
	if err := Set(svc, acc, []byte("проверка")); err != nil {
		t.Fatal(err)
	}
	got, err := Get(svc, acc)
	if err != nil || string(got) != "проверка" {
		t.Errorf("Get: %q %v", got, err)
	}
	if err := Delete(svc, acc); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(svc, acc); !errors.Is(err, ErrNotFound) {
		t.Errorf("after Delete: %v", err)
	}
}

func TestArguments(t *testing.T) {
	if err := Set("", "a", nil); err == nil {
		t.Error("empty service accepted")
	}
	if _, err := Get("s", ""); err == nil {
		t.Error("empty account accepted")
	}
}
