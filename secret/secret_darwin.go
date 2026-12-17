package secret

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The Keychain through Security.framework's SecItem calls, loaded with
// purego: no cgo.

const (
	errSecSuccess               = 0
	errSecUserCanceled          = -128
	errSecNotAvailable          = -25291
	errSecNoSuchKeychain        = -25294
	errSecDuplicateItem         = -25299
	errSecItemNotFound          = -25300
	errSecInteractionNotAllowed = -25308

	kCFStringEncodingUTF8 = 0x08000100
)

var mac struct {
	once sync.Once
	err  error

	cfStringCreateWithBytes func(alloc uintptr, b *byte, n int, enc uint32, external bool) uintptr
	cfDataCreate            func(alloc uintptr, b *byte, n int) uintptr
	cfDataGetLength         func(d uintptr) int
	cfDataGetBytePtr        func(d uintptr) *byte
	cfDictionaryCreate      func(alloc uintptr, keys, values *uintptr, n int, kcb, vcb uintptr) uintptr
	cfRelease               func(o uintptr)

	secItemAdd          func(attrs uintptr, result *uintptr) int32
	secItemCopyMatching func(query uintptr, result *uintptr) int32
	secItemUpdate       func(query, attrs uintptr) int32
	secItemDelete       func(query uintptr) int32

	// Constants: CFStringRefs and CFBooleanRefs the frameworks export,
	// and the addresses of the dictionary callbacks.
	keyCallbacks, valueCallbacks uintptr
	booleanTrue                  uintptr
	class, classGenericPassword  uintptr
	attrService, attrAccount     uintptr
	attrLabel, valueData         uintptr
	returnData, matchLimit       uintptr
	matchLimitOne                uintptr
}

func load() error {
	mac.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			mac.err = unavailable(err)
			return
		}
		sec, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			mac.err = unavailable(err)
			return
		}
		purego.RegisterLibFunc(&mac.cfStringCreateWithBytes, cf, "CFStringCreateWithBytes")
		purego.RegisterLibFunc(&mac.cfDataCreate, cf, "CFDataCreate")
		purego.RegisterLibFunc(&mac.cfDataGetLength, cf, "CFDataGetLength")
		purego.RegisterLibFunc(&mac.cfDataGetBytePtr, cf, "CFDataGetBytePtr")
		purego.RegisterLibFunc(&mac.cfDictionaryCreate, cf, "CFDictionaryCreate")
		purego.RegisterLibFunc(&mac.cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&mac.secItemAdd, sec, "SecItemAdd")
		purego.RegisterLibFunc(&mac.secItemCopyMatching, sec, "SecItemCopyMatching")
		purego.RegisterLibFunc(&mac.secItemUpdate, sec, "SecItemUpdate")
		purego.RegisterLibFunc(&mac.secItemDelete, sec, "SecItemDelete")

		addr := func(lib uintptr, name string) uintptr {
			a, err := purego.Dlsym(lib, name)
			if err != nil && mac.err == nil {
				mac.err = unavailable(err)
			}
			return a
		}
		// A constant's symbol is the address of the variable that holds
		// the reference.
		value := func(lib uintptr, name string) uintptr {
			a := addr(lib, name)
			if a == 0 {
				return 0
			}
			return **(**uintptr)(unsafe.Pointer(&a))
		}
		mac.keyCallbacks = addr(cf, "kCFTypeDictionaryKeyCallBacks")
		mac.valueCallbacks = addr(cf, "kCFTypeDictionaryValueCallBacks")
		mac.booleanTrue = value(cf, "kCFBooleanTrue")
		mac.class = value(sec, "kSecClass")
		mac.classGenericPassword = value(sec, "kSecClassGenericPassword")
		mac.attrService = value(sec, "kSecAttrService")
		mac.attrAccount = value(sec, "kSecAttrAccount")
		mac.attrLabel = value(sec, "kSecAttrLabel")
		mac.valueData = value(sec, "kSecValueData")
		mac.returnData = value(sec, "kSecReturnData")
		mac.matchLimit = value(sec, "kSecMatchLimit")
		mac.matchLimitOne = value(sec, "kSecMatchLimitOne")
	})
	return mac.err
}

// cfObjects collects the objects a call creates, to release them after.
type cfObjects []uintptr

func (o *cfObjects) str(s string) uintptr {
	b := []byte(s)
	var p *byte
	if len(b) > 0 {
		p = &b[0]
	}
	r := mac.cfStringCreateWithBytes(0, p, len(b), kCFStringEncodingUTF8, false)
	*o = append(*o, r)
	return r
}

func (o *cfObjects) data(b []byte) uintptr {
	var p *byte
	if len(b) > 0 {
		p = &b[0]
	}
	r := mac.cfDataCreate(0, p, len(b))
	*o = append(*o, r)
	return r
}

// dict makes a dictionary of key, value pairs.
func (o *cfObjects) dict(kv ...uintptr) uintptr {
	n := len(kv) / 2
	keys, values := make([]uintptr, n), make([]uintptr, n)
	for i := range n {
		keys[i], values[i] = kv[2*i], kv[2*i+1]
	}
	r := mac.cfDictionaryCreate(0, &keys[0], &values[0], n, mac.keyCallbacks, mac.valueCallbacks)
	*o = append(*o, r)
	return r
}

func (o cfObjects) release() {
	for _, r := range o {
		if r != 0 {
			mac.cfRelease(r)
		}
	}
}

// query is what finds the generic password of a service and account.
func (o *cfObjects) query(service, account string, extra ...uintptr) uintptr {
	kv := append([]uintptr{
		mac.class, mac.classGenericPassword,
		mac.attrService, o.str(service),
		mac.attrAccount, o.str(account),
	}, extra...)
	return o.dict(kv...)
}

func status(s int32) error {
	switch s {
	case errSecSuccess:
		return nil
	case errSecItemNotFound:
		return ErrNotFound
	case errSecUserCanceled:
		return ErrCanceled
	case errSecNotAvailable, errSecNoSuchKeychain, errSecInteractionNotAllowed:
		return unavailable(fmt.Errorf("OSStatus %d", s))
	}
	return fmt.Errorf("secret: the Keychain returned OSStatus %d", s)
}

func set(service, account string, secret []byte) error {
	if err := load(); err != nil {
		return err
	}
	var o cfObjects
	defer o.release()
	data := o.data(secret)
	attrs := o.query(service, account, mac.valueData, data, mac.attrLabel, o.str(label(service, account)))
	s := mac.secItemAdd(attrs, nil)
	if s == errSecDuplicateItem {
		s = mac.secItemUpdate(o.query(service, account), o.dict(mac.valueData, data))
	}
	return status(s)
}

func get(service, account string) ([]byte, error) {
	if err := load(); err != nil {
		return nil, err
	}
	var o cfObjects
	defer o.release()
	var res uintptr
	q := o.query(service, account, mac.returnData, mac.booleanTrue, mac.matchLimit, mac.matchLimitOne)
	if err := status(mac.secItemCopyMatching(q, &res)); err != nil {
		return nil, err
	}
	if res == 0 {
		return nil, ErrNotFound
	}
	o = append(o, res)
	n := mac.cfDataGetLength(res)
	if n == 0 {
		return []byte{}, nil
	}
	return append([]byte(nil), unsafe.Slice(mac.cfDataGetBytePtr(res), n)...), nil
}

func del(service, account string) error {
	if err := load(); err != nil {
		return err
	}
	var o cfObjects
	defer o.release()
	return status(mac.secItemDelete(o.query(service, account)))
}

func available() error { return load() }
