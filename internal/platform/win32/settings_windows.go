package win32

import (
	"image/color"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/mago-ui/mago/internal/platform"
)

// readSettings reads the system settings Mago follows.
func readSettings() platform.Settings {
	s := platform.DefaultSettings
	if v, ok := regDWORD(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme"); ok {
		s.ColorScheme = platform.SchemeLight
		if v == 0 {
			s.ColorScheme = platform.SchemeDark
		}
	}
	if v, ok := regDWORD(`Software\Microsoft\Windows\DWM`, "AccentColor"); ok { // 0xAABBGGRR
		s.Accent = color.NRGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 0xff}
		s.HasAccent = true
	}
	// Settings → Accessibility → Text size, in percent (100–225).
	if v, ok := regDWORD(`Software\Microsoft\Accessibility`, "TextScaleFactor"); ok && v >= 100 && v <= 225 {
		s.TextScale = float32(v) / 100
	}
	var ncm nonClientMetrics
	ncm.size = uint32(unsafe.Sizeof(ncm))
	var ok uintptr
	if procSystemParametersInfoForDpi.Find() == nil { // metrics at 96 DPI, so sizes are logical
		ok, _, _ = procSystemParametersInfoForDpi.Call(spiGetNonClientMetrics, uintptr(ncm.size), uintptr(unsafe.Pointer(&ncm)), 0, defaultDPI)
	} else {
		ok, _, _ = procSystemParametersInfoW.Call(spiGetNonClientMetrics, uintptr(ncm.size), uintptr(unsafe.Pointer(&ncm)), 0)
	}
	if ok != 0 {
		s.FontFamily = windows.UTF16ToString(ncm.messageFont.faceName[:])
		if h := ncm.messageFont.height; h < 0 { // character height in pixels at 96 DPI
			s.FontSize = float32(-h) * 72 / defaultDPI
		}
	}
	if ms, _, _ := procGetDoubleClickTime.Call(); ms != 0 {
		s.DoubleClick = time.Duration(ms) * time.Millisecond
	}
	if procGetSystemMetricsForDpi.Find() == nil {
		if cx, _, _ := procGetSystemMetricsForDpi.Call(smCxDoubleClk, defaultDPI); cx != 0 {
			s.DoubleClickDistance = int(cx) / 2 // the box is centered on the first click
		}
	}
	switch ms, _, _ := procGetCaretBlinkTime.Call(); {
	case uint32(ms) == infiniteCaretBlink:
		s.CaretBlink = 0
	case ms != 0:
		s.CaretBlink = 2 * time.Duration(ms) * time.Millisecond // Windows gives the on (or off) time
	}
	var anim int32 = 1
	if r, _, _ := procSystemParametersInfoW.Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&anim)), 0); r != 0 {
		s.ReduceMotion = anim == 0
	}
	return s
}

func regDWORD(path, name string) (uint32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer func() { _ = k.Close() }()
	v, _, err := k.GetIntegerValue(name)
	return uint32(v), err == nil
}
