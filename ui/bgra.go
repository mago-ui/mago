package ui

import (
	"encoding/binary"
	"unsafe"
)

// littleEndian is set where a uint32 is stored low byte first, as BGRA
// bytes read as 0xAARRGGBB.
var littleEndian = binary.NativeEndian.Uint16([]byte{1, 0}) == 1

// bgraRow converts a row of BGRA bytes to opaque pixels.
func bgraRow(dst []uint32, src []byte) {
	if littleEndian && len(dst) > 0 && len(src) >= 4*len(dst) && uintptr(unsafe.Pointer(&src[0]))%4 == 0 {
		s := unsafe.Slice((*uint32)(unsafe.Pointer(&src[0])), len(dst))
		for i, p := range s {
			dst[i] = p | opaque
		}
		return
	}
	for i := range dst {
		q := src[4*i : 4*i+4 : 4*i+4]
		dst[i] = opaque | uint32(q[2])<<16 | uint32(q[1])<<8 | uint32(q[0])
	}
}
