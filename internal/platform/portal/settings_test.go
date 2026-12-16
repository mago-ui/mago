package portal

import (
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/mago-ui/mago/internal/platform"
)

func TestParseKDE(t *testing.T) {
	// What KDE Plasma 6's portal returns (trimmed).
	s := Parse(map[string]map[string]any{
		"org.freedesktop.appearance": {"color-scheme": uint32(1), "reduced-motion": uint32(0),
			"accent-color": []any{0.239216, 0.682353, 0.913725}},
		"org.kde.kdeglobals.General": {"font": "Noto Sans,10,-1,5,50,0,0,0,0,0"},
		"org.kde.kdeglobals.KDE":     {"DoubleClickInterval": "350"},
	})
	if s.ColorScheme != platform.SchemeDark || !s.HasAccent || s.Accent != (color.NRGBA{61, 174, 233, 255}) ||
		s.FontFamily != "Noto Sans" || s.FontSize != 10 || s.DoubleClick != 350*time.Millisecond || s.ReduceMotion {
		t.Errorf("KDE: %+v", s)
	}
}

func TestParseGNOME(t *testing.T) {
	s := Parse(map[string]map[string]any{
		"org.freedesktop.appearance":          {"color-scheme": uint32(2), "accent-color": []float64{-1, -1, -1}},
		"org.gnome.desktop.interface":         {"font-name": "Cantarell Bold 11.5", "enable-animations": false, "cursor-blink-time": int32(1200)},
		"org.gnome.desktop.peripherals.mouse": {"double-click": int32(400)},
	})
	if s.ColorScheme != platform.SchemeLight || s.HasAccent || s.FontFamily != "Cantarell Bold" || s.FontSize != 11.5 ||
		!s.ReduceMotion || s.CaretBlink != 1200*time.Millisecond || s.DoubleClick != 400*time.Millisecond {
		t.Errorf("GNOME: %+v", s)
	}
	if s := Parse(map[string]map[string]any{"org.gnome.desktop.interface": {"text-scaling-factor": 1.25}}); s.TextScale != 1.25 {
		t.Errorf("text scale %v", s.TextScale)
	}
	if s := Parse(map[string]map[string]any{"org.gnome.desktop.interface": {"text-scaling-factor": 9.0}}); s.TextScale != 1 {
		t.Errorf("an absurd text scale was taken: %v", s.TextScale)
	}
	if s := Parse(map[string]map[string]any{"org.gnome.desktop.interface": {"cursor-blink": false}}); s.CaretBlink != 0 {
		t.Errorf("no blink: %v", s.CaretBlink)
	}
	if s := Parse(nil); s != platform.DefaultSettings {
		t.Errorf("empty: %+v", s)
	}
}

// TestPortal reads the real portal when there is a session bus.
func TestPortal(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no session bus")
	}
	w, err := Watch(nil)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = w.Close() }()
	s, err := w.Read()
	if err != nil {
		t.Skip(err)
	}
	t.Logf("%+v", s)
}
