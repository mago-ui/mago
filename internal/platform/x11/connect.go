package x11

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"strconv"
	"strings"
)

// displayNumber returns the display number of a local DISPLAY (":1",
// ":0.0", "unix:0"); ok is false for a remote one.
func displayNumber(display string) (string, bool) {
	host, rest, found := strings.Cut(display, ":")
	if !found || host != "" && host != "unix" {
		return "", false
	}
	num, _, _ := strings.Cut(rest, ".")
	return num, num != ""
}

// xauthCookie finds the MIT-MAGIC-COOKIE-1 of a local display in an
// Xauthority file, as hex; "" if there is none. Entries are a family,
// then the address, the display number, the protocol name and its data,
// each a big-endian length and bytes.
func xauthCookie(file []byte, number, hostname string) string {
	var any string
	for len(file) >= 2 {
		family := binary.BigEndian.Uint16(file)
		file = file[2:]
		var fields [4][]byte
		for i := range fields {
			if len(file) < 2 {
				return any
			}
			n := int(binary.BigEndian.Uint16(file))
			if len(file) < 2+n {
				return any
			}
			fields[i], file = file[2:2+n], file[2+n:]
		}
		addr, num, name, data := string(fields[0]), string(fields[1]), string(fields[2]), fields[3]
		if name != "MIT-MAGIC-COOKIE-1" || len(data) != 16 || num != "" && num != number {
			continue
		}
		const local, wild = 256, 0xffff
		switch {
		case family == wild, family == local && addr == hostname:
			return hex.EncodeToString(data)
		case family == local && any == "":
			any = hex.EncodeToString(data) // XWayland writes another host name
		}
	}
	return any
}

// readXauth reads the user's Xauthority file.
func readXauth() []byte {
	path := os.Getenv("XAUTHORITY")
	if path == "" {
		home, _ := os.UserHomeDir()
		path = home + "/.Xauthority"
	}
	b, _ := os.ReadFile(path)
	return b
}

// parseXftScale finds Xft.dpi in X resources and returns it over 96.
func parseXftScale(resources string) float64 {
	for line := range strings.SplitSeq(resources, "\n") {
		if v, ok := strings.CutPrefix(line, "Xft.dpi:"); ok {
			if dpi, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && dpi > 0 {
				return dpi / 96
			}
		}
	}
	return 1
}
