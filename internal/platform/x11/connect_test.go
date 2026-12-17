package x11

import (
	"encoding/binary"
	"testing"
)

func TestDisplayNumber(t *testing.T) {
	for in, want := range map[string]string{":0": "0", ":1.0": "1", "unix:2": "2", "host:0": "", ":": ""} {
		got, ok := displayNumber(in)
		if got != want || ok != (want != "") {
			t.Errorf("displayNumber(%q) = %q, %v", in, got, ok)
		}
	}
}

func TestXauthCookie(t *testing.T) {
	var f []byte
	entry := func(family uint16, addr, num, name string, data []byte) {
		f = binary.BigEndian.AppendUint16(f, family)
		for _, b := range [][]byte{[]byte(addr), []byte(num), []byte(name), data} {
			f = binary.BigEndian.AppendUint16(f, uint16(len(b)))
			f = append(f, b...)
		}
	}
	cookie := func(b byte) []byte {
		c := make([]byte, 16)
		c[0] = b
		return c
	}
	entry(256, "other", "0", "MIT-MAGIC-COOKIE-1", cookie(1))
	entry(256, "box", "1", "MIT-MAGIC-COOKIE-1", cookie(2))
	entry(256, "box", "0", "XDM-AUTHORIZATION-1", cookie(3))
	entry(256, "box", "0", "MIT-MAGIC-COOKIE-1", cookie(4))
	if c := xauthCookie(f, "0", "box"); c != "04000000000000000000000000000000" {
		t.Errorf("box :0: %s", c)
	}
	if c := xauthCookie(f, "0", "elsewhere"); c != "01000000000000000000000000000000" {
		t.Errorf("another host name: %s", c)
	}
	if c := xauthCookie(f[:10], "0", "box"); c != "" {
		t.Errorf("cut file: %s", c)
	}
}

func TestXftScale(t *testing.T) {
	if s := parseXftScale("Xft.antialias:\t1\nXft.dpi:\t144\n"); s != 1.5 {
		t.Errorf("scale %v", s)
	}
	if s := parseXftScale("Xft.dpi: x"); s != 1 {
		t.Errorf("bad dpi: %v", s)
	}
}
