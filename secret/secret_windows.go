package secret

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32   = windows.NewLazySystemDLL("advapi32.dll")
	credWrite  = advapi32.NewProc("CredWriteW")
	credRead   = advapi32.NewProc("CredReadW")
	credDelete = advapi32.NewProc("CredDeleteW")
	credFree   = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	// maxBlob is CRED_MAX_CREDENTIAL_BLOB_SIZE.
	maxBlob = 5 * 512

	errNotFound          = syscall.Errno(1168) // ERROR_NOT_FOUND
	errNoSuchLogonSesson = syscall.Errno(1312) // ERROR_NO_SUCH_LOGON_SESSION
)

// credential is CREDENTIALW.
type credential struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// target is the credential's name, as other libraries write it.
func target(service, account string) (*uint16, error) {
	return windows.UTF16PtrFromString(service + ":" + account)
}

func credErr(err error) error {
	switch {
	case errors.Is(err, errNotFound):
		return ErrNotFound
	case errors.Is(err, errNoSuchLogonSesson):
		return unavailable(err)
	}
	return fmt.Errorf("secret: %w", err)
}

func set(service, account string, secret []byte) error {
	if len(secret) > maxBlob {
		return fmt.Errorf("secret: %d bytes, the Credential Manager keeps at most %d", len(secret), maxBlob)
	}
	t, err := target(service, account)
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString(account)
	if err != nil {
		return err
	}
	comment, err := windows.UTF16PtrFromString(label(service, account))
	if err != nil {
		return err
	}
	c := credential{Type: credTypeGeneric, TargetName: t, Comment: comment, UserName: user,
		Persist: credPersistLocalMachine, CredentialBlobSize: uint32(len(secret))}
	if len(secret) > 0 {
		c.CredentialBlob = &secret[0]
	}
	if r, _, err := credWrite.Call(uintptr(unsafe.Pointer(&c)), 0); r == 0 {
		return credErr(err)
	}
	return nil
}

func get(service, account string) ([]byte, error) {
	t, err := target(service, account)
	if err != nil {
		return nil, err
	}
	var c *credential
	if r, _, err := credRead.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&c))); r == 0 {
		return nil, credErr(err)
	}
	defer credFree.Call(uintptr(unsafe.Pointer(c)))
	if c.CredentialBlobSize == 0 {
		return []byte{}, nil
	}
	return append([]byte(nil), unsafe.Slice(c.CredentialBlob, c.CredentialBlobSize)...), nil
}

func del(service, account string) error {
	t, err := target(service, account)
	if err != nil {
		return err
	}
	if r, _, err := credDelete.Call(uintptr(unsafe.Pointer(t)), credTypeGeneric, 0); r == 0 {
		return credErr(err)
	}
	return nil
}

// available reads a credential no one writes: a session without a
// credential store (a service account) fails differently than with
// "not found".
func available() error {
	if err := advapi32.Load(); err != nil {
		return unavailable(err)
	}
	if _, err := get("mago-secret-probe", "-"); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}
