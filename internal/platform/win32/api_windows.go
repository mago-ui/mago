package win32

// Win32 functions through golang.org/x/sys/windows (LazyDLL + syscall), no
// cgo. Optional functions (newer Windows) are checked with Find before use.

import "golang.org/x/sys/windows"

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	imm32  = windows.NewLazySystemDLL("imm32.dll")
	dwmapi = windows.NewLazySystemDLL("dwmapi.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShutdownBlockReasonCreate     = user32.NewProc("ShutdownBlockReasonCreate")
	procShutdownBlockReasonDestroy    = user32.NewProc("ShutdownBlockReasonDestroy")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procBeginPaint                    = user32.NewProc("BeginPaint")
	procEndPaint                      = user32.NewProc("EndPaint")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSetCursor                     = user32.NewProc("SetCursor")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procAdjustWindowRectExForDpi      = user32.NewProc("AdjustWindowRectExForDpi")
	procGetDC                         = user32.NewProc("GetDC")
	procReleaseDC                     = user32.NewProc("ReleaseDC")
	procClientToScreen                = user32.NewProc("ClientToScreen")
	procScreenToClient                = user32.NewProc("ScreenToClient")
	procGetKeyState                   = user32.NewProc("GetKeyState")
	procMapVirtualKeyW                = user32.NewProc("MapVirtualKeyW")
	procTrackMouseEvent               = user32.NewProc("TrackMouseEvent")
	procSetCapture                    = user32.NewProc("SetCapture")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procGetMessageExtraInfo           = user32.NewProc("GetMessageExtraInfo")
	procGetDoubleClickTime            = user32.NewProc("GetDoubleClickTime")
	procGetCaretBlinkTime             = user32.NewProc("GetCaretBlinkTime")
	procGetSystemMetricsForDpi        = user32.NewProc("GetSystemMetricsForDpi")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procSystemParametersInfoForDpi    = user32.NewProc("SystemParametersInfoForDpi")
	procOpenClipboard                 = user32.NewProc("OpenClipboard")
	procCloseClipboard                = user32.NewProc("CloseClipboard")
	procEmptyClipboard                = user32.NewProc("EmptyClipboard")
	procGetClipboardData              = user32.NewProc("GetClipboardData")
	procSetClipboardData              = user32.NewProc("SetClipboardData")
	procIsClipboardFormatAvailable    = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormatW      = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardOwner             = user32.NewProc("GetClipboardOwner")
	procAddClipboardFormatListener    = user32.NewProc("AddClipboardFormatListener")

	procStretchDIBits = gdi32.NewProc("StretchDIBits")

	procImmGetContext           = imm32.NewProc("ImmGetContext")
	procImmReleaseContext       = imm32.NewProc("ImmReleaseContext")
	procImmGetCompositionString = imm32.NewProc("ImmGetCompositionStringW")
	procImmSetCompositionWindow = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow   = imm32.NewProc("ImmSetCandidateWindow")
	procImmAssociateContextEx   = imm32.NewProc("ImmAssociateContextEx")

	procDwmFlush              = dwmapi.NewProc("DwmFlush")
	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

const (
	wmSize                   = 0x0005
	wmSetFocus               = 0x0007
	wmKillFocus              = 0x0008
	wmPaint                  = 0x000F
	wmClose                  = 0x0010
	wmQueryEndSession        = 0x0011
	wmEndSession             = 0x0016
	wmEraseBkgnd             = 0x0014
	wmSettingChange          = 0x001A
	wmSetCursor              = 0x0020
	wmGetMinMaxInfo          = 0x0024
	wmNCDestroy              = 0x0082
	wmKeyDown                = 0x0100
	wmKeyUp                  = 0x0101
	wmChar                   = 0x0102
	wmSysKeyDown             = 0x0104
	wmSysKeyUp               = 0x0105
	wmSysChar                = 0x0106
	wmSysCommand             = 0x0112
	wmMouseMove              = 0x0200
	wmLButtonDown            = 0x0201
	wmLButtonUp              = 0x0202
	wmRButtonDown            = 0x0204
	wmRButtonUp              = 0x0205
	wmMButtonDown            = 0x0207
	wmMButtonUp              = 0x0208
	wmMouseWheel             = 0x020A
	wmXButtonDown            = 0x020B
	wmXButtonUp              = 0x020C
	wmMouseHWheel            = 0x020E
	wmCaptureChanged         = 0x0215
	wmImeStartComposition    = 0x010D
	wmImeEndComposition      = 0x010E
	wmImeComposition         = 0x010F
	wmImeSetContext          = 0x0281
	wmImeRequest             = 0x0288
	wmMouseLeave             = 0x02A3
	wmDpiChanged             = 0x02E0
	wmThemeChanged           = 0x031A
	wmDwmColorizationChanged = 0x0320
	wmApp                    = 0x8000

	sizeMinimized = 1
	sizeMaximized = 2

	scKeyMenu = 0xF100
	htClient  = 1

	vkShift      = 0x10
	vkControl    = 0x11
	vkMenu       = 0x12
	vkCapital    = 0x14
	vkProcessKey = 0xE5
	vkLWin       = 0x5B
	vkRWin       = 0x5C
	vkNumLock    = 0x90

	mapvkVKToChar  = 2
	mapvkVKToVscEx = 4

	tmeLeave = 0x00000002

	imrQueryCharPosition = 0x0006
	iscShowUICompWindow  = 0x80000000
	gcsCompStr           = 0x0008
	gcsCompAttr          = 0x0010
	gcsCursorPos         = 0x0080
	gcsResultStr         = 0x0800
	cfsPoint             = 0x0002
	cfsExclude           = 0x0080
	iaceDefault          = 0x0010

	wsOverlappedWindow = 0x00CF0000
	cwUseDefault       = 0x80000000
	swShow             = 5
	swpNoMove          = 0x0002
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	hwndMessage        = ^uintptr(2) // (HWND)-3

	cfUnicodeText = 13

	wmRenderFormat     = 0x0305
	wmRenderAllFormats = 0x0306
	wmDestroyClipboard = 0x0307
	wmClipboardUpdate  = 0x031D
	cfDIB              = 8
	cfDIBV5            = 17
	gmemMoveable       = 0x0002

	spiGetNonClientMetrics     = 0x0029
	spiGetClientAreaAnimation  = 0x1042
	smCxDoubleClk              = 36
	dwmwaUseImmersiveDarkMode  = 20
	dibRGBColors               = 0
	srcCopy                    = 0x00CC0020
	dpiAwarenessPerMonitorV2   = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, (HANDLE)-4
	penOrTouchSignatureMask    = 0xFFFFFF00
	penOrTouchSignature        = 0xFF515700
	penOrTouchTouchFlag        = 0x80
	defaultDPI                 = 96
	infiniteCaretBlink         = 0xFFFFFFFF
	frameWaitDuringLiveResize  = 100 // ms the window thread waits for a frame at the new size
	clipboardOpenAttempts      = 20
	clipboardOpenRetryInterval = 5 // ms
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   windows.Handle
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type point struct{ x, y int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc       uintptr
	erase     int32
	rcPaint   rect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type minMaxInfo struct {
	_, _, _, minTrackSize, _ point // ptReserved, ptMaxSize, ptMaxPosition, ptMinTrackSize, ptMaxTrackSize
}

type trackMouseEvent struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

type compositionForm struct {
	style uint32
	pos   point
	area  rect
}

type candidateForm struct {
	index uint32
	style uint32
	pos   point
	area  rect
}

type imeCharPosition struct {
	_, _       uint32 // dwSize, dwCharPos
	pt         point
	lineHeight uint32
	document   rect
}

type logFont struct {
	height, width, escapement, orientation, weight int32
	italic, underline, strikeOut, charSet          byte
	outPrecision, clipPrecision, quality, pitch    byte
	faceName                                       [32]uint16
}

type nonClientMetrics struct {
	size                                   uint32
	borderWidth, scrollWidth, scrollHeight int32
	captionWidth, captionHeight            int32
	captionFont                            logFont
	smCaptionWidth, smCaptionHeight        int32
	smCaptionFont                          logFont
	menuWidth, menuHeight                  int32
	menuFont, statusFont, messageFont      logFont
	paddedBorderWidth                      int32
}
