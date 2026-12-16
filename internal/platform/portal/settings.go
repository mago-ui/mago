// Package portal reads system settings on Linux from xdg-desktop-portal
// (org.freedesktop.portal.Settings), which GNOME, KDE and other desktops
// implement, and watches them for changes.
package portal

import (
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

// Namespaces are the setting groups Mago reads.
var Namespaces = []string{
	"org.freedesktop.appearance",
	"org.gnome.desktop.interface",
	"org.gnome.desktop.peripherals.mouse",
	"org.kde.kdeglobals.General",
	"org.kde.kdeglobals.KDE",
}

// Parse turns the portal's settings (namespace → key → value, values as
// D-Bus decodes them) into platform settings. The freedesktop keys win;
// then GNOME's, then KDE's.
func Parse(all map[string]map[string]any) platform.Settings {
	s := platform.DefaultSettings
	app := all["org.freedesktop.appearance"]
	gnome := all["org.gnome.desktop.interface"]
	mouse := all["org.gnome.desktop.peripherals.mouse"]
	kdeGeneral := all["org.kde.kdeglobals.General"]
	kde := all["org.kde.kdeglobals.KDE"]

	switch v, _ := toInt(app["color-scheme"]); v {
	case 1:
		s.ColorScheme = platform.SchemeDark
	case 2:
		s.ColorScheme = platform.SchemeLight
	}
	if rgb, ok := floats(app["accent-color"]); ok && len(rgb) == 3 {
		inRange := true
		var c [3]uint8
		for i, v := range rgb {
			if v < 0 || v > 1 {
				inRange = false
			}
			c[i] = uint8(math.Round(v * 255))
		}
		if inRange { // out of range means "not set"
			s.Accent, s.HasAccent = color.NRGBA{c[0], c[1], c[2], 0xff}, true
		}
	}
	if v, ok := toInt(app["reduced-motion"]); ok {
		s.ReduceMotion = v == 1
	} else if b, ok := gnome["enable-animations"].(bool); ok {
		s.ReduceMotion = !b
	} else if f, ok := toFloat(kde["AnimationDurationFactor"]); ok {
		s.ReduceMotion = f == 0
	}

	if name, ok := gnome["font-name"].(string); ok && name != "" {
		s.FontFamily, s.FontSize = gnomeFont(name)
	} else if f, ok := kdeGeneral["font"].(string); ok && f != "" {
		s.FontFamily, s.FontSize = kdeFont(f)
	}

	if f, ok := toFloat(gnome["text-scaling-factor"]); ok && f >= 0.5 && f <= 3 {
		s.TextScale = float32(f)
	}

	if ms, ok := toInt(mouse["double-click"]); ok && ms > 0 {
		s.DoubleClick = time.Duration(ms) * time.Millisecond
	} else if ms, ok := toInt(kde["DoubleClickInterval"]); ok && ms > 0 {
		s.DoubleClick = time.Duration(ms) * time.Millisecond
	}

	if b, ok := gnome["cursor-blink"].(bool); ok && !b {
		s.CaretBlink = 0
	} else if ms, ok := toInt(gnome["cursor-blink-time"]); ok && ms > 0 { // a full on-off cycle
		s.CaretBlink = time.Duration(ms) * time.Millisecond
	}
	return s
}

// gnomeFont splits "Noto Sans Bold 10" into family and size.
func gnomeFont(s string) (string, float32) {
	f := strings.Fields(s)
	if len(f) > 1 {
		if size, err := strconv.ParseFloat(f[len(f)-1], 32); err == nil {
			return strings.Join(f[:len(f)-1], " "), float32(size)
		}
	}
	return s, platform.DefaultSettings.FontSize
}

// kdeFont reads a Qt font string: "Noto Sans,10,-1,5,50,0,0,0,0,0".
func kdeFont(s string) (string, float32) {
	f := strings.Split(s, ",")
	size := platform.DefaultSettings.FontSize
	if len(f) > 1 {
		if v, err := strconv.ParseFloat(f[1], 32); err == nil && v > 0 {
			size = float32(v)
		}
	}
	return f[0], size
}

// floats reads a D-Bus struct of doubles, which godbus decodes as []any.
func floats(v any) ([]float64, bool) {
	switch x := v.(type) {
	case []float64:
		return x, true
	case []any:
		out := make([]float64, len(x))
		for i, e := range x {
			f, ok := e.(float64)
			if !ok {
				return nil, false
			}
			out[i] = f
		}
		return out, true
	}
	return nil, false
}

// toInt accepts the integer types D-Bus decodes and KDE's strings.
func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case uint32:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	if n, ok := toInt(v); ok {
		return float64(n), true
	}
	return 0, false
}
