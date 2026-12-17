package win32

// COM objects made in Go, for OLE drag and drop: each starts with a
// pointer to its method table, whose entries are windows.NewCallback
// functions made once. The objects are kept in a table by address while
// anyone holds a reference, so the collector leaves them, and methods
// find their object there.

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	sOK          = 0
	sFalse       = 1
	eNotImpl     = 0x80004001
	eNoInterface = 0x80004002
	ePointer     = 0x80004003
)

var iidIUnknown = windows.GUID{Data1: 0x00000000, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

// comBase is the head of every COM object made here: its address is the
// object's.
type comBase struct {
	vtbl uintptr // the address of a method table, a package variable
	refs int32
	iids []windows.GUID // the interfaces it answers besides IUnknown
}

type comObject interface{ base() *comBase }

func (b *comBase) base() *comBase { return b }

var comObjects struct {
	sync.Mutex
	m map[uintptr]comObject
}

// comNew registers o with one reference, the caller's, and returns its
// address.
func comNew(o comObject, vtbl *uintptr, iids ...windows.GUID) uintptr {
	b := o.base()
	b.vtbl, b.refs, b.iids = uintptr(unsafe.Pointer(vtbl)), 1, iids
	p := uintptr(unsafe.Pointer(b))
	comObjects.Lock()
	if comObjects.m == nil {
		comObjects.m = map[uintptr]comObject{}
	}
	comObjects.m[p] = o
	comObjects.Unlock()
	return p
}

// comFind returns the object at this, nil if none.
func comFind(this uintptr) comObject {
	comObjects.Lock()
	defer comObjects.Unlock()
	return comObjects.m[this]
}

func comFindAs[T comObject](this uintptr) (T, bool) {
	o, ok := comFind(this).(T)
	return o, ok
}

// The IUnknown methods, shared by every object.
var (
	cbQueryInterface = windows.NewCallback(func(this uintptr, iid *windows.GUID, out *uintptr) uintptr {
		if out == nil {
			return ePointer
		}
		*out = 0
		o := comFind(this)
		if o == nil || iid == nil {
			return eNoInterface
		}
		b := o.base()
		ok := *iid == iidIUnknown
		for _, i := range b.iids {
			ok = ok || *iid == i
		}
		if !ok {
			return eNoInterface
		}
		comObjects.Lock()
		b.refs++
		comObjects.Unlock()
		*out = this
		return sOK
	})
	cbAddRef = windows.NewCallback(func(this uintptr) uintptr {
		comObjects.Lock()
		defer comObjects.Unlock()
		o := comObjects.m[this]
		if o == nil {
			return 0
		}
		o.base().refs++
		return uintptr(o.base().refs)
	})
	cbRelease = windows.NewCallback(func(this uintptr) uintptr { return uintptr(comUnref(this)) })
)

// comUnref drops a reference and forgets the object at the last one.
func comUnref(this uintptr) int32 {
	comObjects.Lock()
	defer comObjects.Unlock()
	o := comObjects.m[this]
	if o == nil {
		return 0
	}
	b := o.base()
	b.refs--
	if b.refs <= 0 {
		delete(comObjects.m, this)
		return 0
	}
	return b.refs
}

// wide reports whether a POINTL argument comes in one word (64-bit
// Windows) rather than two (32-bit).
const wide = unsafe.Sizeof(uintptr(0)) == 8

// pointl splits a POINTL passed in one 64-bit word.
func pointl(v uintptr) point {
	u := uint64(v)
	return point{int32(uint32(u)), int32(uint32(u >> 32))}
}
