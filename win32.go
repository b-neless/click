package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pUpdateLayeredWindow           = user32.NewProc("UpdateLayeredWindow")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetAncestor                   = user32.NewProc("GetAncestor")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pIsIconic                      = user32.NewProc("IsIconic")
	pGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	pDestroyIcon                   = user32.NewProc("DestroyIcon")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	pSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	pCallNextHookEx                = user32.NewProc("CallNextHookEx")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW                  = kernel32.NewProc("CreateMutexW")
	pCloseHandle                   = kernel32.NewProc("CloseHandle")
	pOpenProcess                   = kernel32.NewProc("OpenProcess")
	pQueryFullProcessImageNameW    = kernel32.NewProc("QueryFullProcessImageNameW")
	pCreateCompatibleDC            = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC                      = gdi32.NewProc("DeleteDC")
	pCreateDIBSection              = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap                  = gdi32.NewProc("CreateBitmap")
	pSelectObject                  = gdi32.NewProc("SelectObject")
	pDeleteObject                  = gdi32.NewProc("DeleteObject")
	pShellNotifyIconW              = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW                 = shell32.NewProc("ShellExecuteW")
	pCoInitializeEx                = ole32.NewProc("CoInitializeEx")
	pCoCreateInstance              = ole32.NewProc("CoCreateInstance")
	pDwmGetWindowAttribute         = dwmapi.NewProc("DwmGetWindowAttribute")
)

const (
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmNull          = 0x0000
	wmTimer         = 0x0113
	wmHotkey        = 0x0312
	wmNCHitTest     = 0x0084
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmMouseWheel    = 0x020A
	wmMouseHWheel   = 0x020E
	wmApp           = 0x8000

	wsPopup          = 0x80000000
	wsExTopmost      = 0x00000008
	wsExTransparent  = 0x00000020
	wsExToolWindow   = 0x00000080
	wsExLayered      = 0x00080000
	wsExNoActivate   = 0x08000000
	htTransparent    = ^uintptr(0) // -1
	swHide           = 0
	swShowNoActivate = 4
	swShowNormal     = 1

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
	hwndTopmost   = ^uintptr(0) // -1

	ulwAlpha    = 0x02
	acSrcOver   = 0x00
	acSrcAlpha  = 0x01
	gaRoot      = 2
	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000

	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfChecked   = 0x0008
	mfSeparator = 0x0800
	tpmRightBtn = 0x0002
	tpmNoNotify = 0x0080
	tpmRetCmd   = 0x0100

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2
	nifMsg    = 0x01
	nifIcon   = 0x02
	nifTip    = 0x04
	nifInfo   = 0x10
	niifInfo  = 0x01

	whMouseLL = 14

	mbOK        = 0x0
	mbIconError = 0x10
	mbIconInfo  = 0x40

	processQueryLimited  = 0x1000
	errorAlreadyExists   = 183
	dwmwaExtendedFrame   = 9
	dibRGBColors         = 0
	idcArrow             = 32512
	dpiPerMonitorAwareV2 = ^uintptr(3) // -4
)

type point struct{ X, Y int32 }
type size struct{ CX, CY int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) w() int32 { return r.Right - r.Left }
func (r rect) h() int32 { return r.Bottom - r.Top }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type guid struct {
	D1 uint32
	D2 uint16
	D3 uint16
	D4 [8]byte
}

type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        guid
	BalloonIcon     uintptr
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func copyU16(dst []uint16, s string) {
	src, _ := syscall.UTF16FromString(s)
	if len(src) > len(dst) {
		src = src[:len(dst)]
		src[len(src)-1] = 0
	}
	n := copy(dst, src)
	for i := n; i < len(dst); i++ {
		dst[i] = 0
	}
}

func messageBox(text, title string, flags uintptr) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), flags)
}

func postMessage(hwnd uintptr, m uint32, w, l uintptr) {
	pPostMessageW.Call(hwnd, uintptr(m), w, l)
}

// windowBounds returns the visible bounds of a top-level window (without the
// invisible resize borders Windows 10/11 adds), in physical pixels.
func windowBounds(hwnd uintptr) rect {
	var r rect
	if pDwmGetWindowAttribute.Find() == nil {
		if hr, _, _ := pDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrame, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r)); hr == 0 {
			return r
		}
	}
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

// ---- extras for the control window ----

var (
	pBeginPaint               = user32.NewProc("BeginPaint")
	pEndPaint                 = user32.NewProc("EndPaint")
	pGetClientRect            = user32.NewProc("GetClientRect")
	pInvalidateRect           = user32.NewProc("InvalidateRect")
	pFillRect                 = user32.NewProc("FillRect")
	pDrawTextW                = user32.NewProc("DrawTextW")
	pSetCapture               = user32.NewProc("SetCapture")
	pReleaseCapture           = user32.NewProc("ReleaseCapture")
	pTrackMouseEvent          = user32.NewProc("TrackMouseEvent")
	pSetCursor                = user32.NewProc("SetCursor")
	pGetDpiForWindow          = user32.NewProc("GetDpiForWindow")
	pAdjustWindowRectEx       = user32.NewProc("AdjustWindowRectEx")
	pAdjustWindowRectExForDpi = user32.NewProc("AdjustWindowRectExForDpi")
	pSystemParametersInfoW    = user32.NewProc("SystemParametersInfoW")
	pSendMessageW             = user32.NewProc("SendMessageW")
	pFindWindowW              = user32.NewProc("FindWindowW")
	pToUnicodeEx              = user32.NewProc("ToUnicodeEx")
	pMapVirtualKeyExW         = user32.NewProc("MapVirtualKeyExW")
	pGetKeyboardLayout        = user32.NewProc("GetKeyboardLayout")
	pCreateSolidBrush         = gdi32.NewProc("CreateSolidBrush")
	pCreatePen                = gdi32.NewProc("CreatePen")
	pGetStockObject           = gdi32.NewProc("GetStockObject")
	pRoundRect                = gdi32.NewProc("RoundRect")
	pEllipse                  = gdi32.NewProc("Ellipse")
	pSetBkMode                = gdi32.NewProc("SetBkMode")
	pSetTextColor             = gdi32.NewProc("SetTextColor")
	pCreateFontW              = gdi32.NewProc("CreateFontW")
	pCreateCompatibleBitmap   = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt                   = gdi32.NewProc("BitBlt")
	pGetDeviceCaps            = gdi32.NewProc("GetDeviceCaps")
)

const (
	wmSetCursor   = 0x0020
	wmPaint       = 0x000F
	wmEraseBkgnd  = 0x0014
	wmSetIcon     = 0x0080
	wmKeyDown     = 0x0100
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMouseLeave  = 0x02A3
	wmDpiChanged  = 0x02E0

	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	cwUseDefault  = 0x80000000

	swMinimize        = 6
	swShowMinNoActive = 7
	swRestore         = 9
	swpNoZOrder       = 0x0004

	htClient    = 1
	idcHand     = 32649
	tmeLeave    = 0x02
	spiWorkArea = 0x0030
	logPixelsX  = 88
	srcCopy     = 0x00CC0020
	nullBrush   = 5
	iconSmall   = 0
	iconBig     = 1

	dtLeft       = 0x0000
	dtRight      = 0x0002
	dtVCenter    = 0x0004
	dtWordBreak  = 0x0010
	dtSingleLine = 0x0020
	dtNoPrefix   = 0x0800
	dtEndEllip   = 0x8000

	vkTab    = 0x09
	vkReturn = 0x0D
	vkEscape = 0x1B
	vkSpace  = 0x20
)

type paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

type trackMouseEvent struct {
	Size      uint32
	Flags     uint32
	Track     uintptr
	HoverTime uint32
}

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

// altGrTypes reports whether Ctrl+Alt+key types a character on the current
// keyboard layout (e.g. Ctrl+Alt+Q is "@" on German keyboards). Such keys
// must not be grabbed as global shortcuts.
func altGrTypes(vk uintptr) bool {
	if pToUnicodeEx.Find() != nil {
		return false
	}
	hkl, _, _ := pGetKeyboardLayout.Call(0)
	sc, _, _ := pMapVirtualKeyExW.Call(vk, 0, hkl)
	var ks [256]byte
	ks[0x11], ks[0x12], ks[0xA2], ks[0xA5] = 0x80, 0x80, 0x80, 0x80 // Ctrl, Alt, LCtrl, RAlt
	var buf [8]uint16
	n, _, _ := pToUnicodeEx.Call(vk, sc, uintptr(unsafe.Pointer(&ks[0])), uintptr(unsafe.Pointer(&buf[0])), 8, 4, hkl)
	return int32(n) < 0 || (int32(n) > 0 && buf[0] >= 0x20)
}
