package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"portdock/internal/window"
)

var (
	user32DLL   = windows.NewLazySystemDLL("user32.dll")
	gdi32DLL    = windows.NewLazySystemDLL("gdi32.dll")
	dwmapiDLL   = windows.NewLazySystemDLL("dwmapi.dll")
	kernel32DLL = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW      = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32DLL.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32DLL.NewProc("DefWindowProcW")
	procShowWindow            = user32DLL.NewProc("ShowWindow")
	procUpdateWindow          = user32DLL.NewProc("UpdateWindow")
	procGetMessageW           = user32DLL.NewProc("GetMessageW")
	procTranslateMessage      = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW      = user32DLL.NewProc("DispatchMessageW")
	procPostQuitMessage       = user32DLL.NewProc("PostQuitMessage")
	procDestroyWindow         = user32DLL.NewProc("DestroyWindow")
	procSetWindowPos          = user32DLL.NewProc("SetWindowPos")
	procGetWindowRect         = user32DLL.NewProc("GetWindowRect")
	procGetClientRect         = user32DLL.NewProc("GetClientRect")
	procMonitorFromWindow     = user32DLL.NewProc("MonitorFromWindow")
	procGetMonitorInfoW       = user32DLL.NewProc("GetMonitorInfoW")
	procSetProcessDpiAwareCtx = user32DLL.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware    = user32DLL.NewProc("SetProcessDPIAware")
	procLoadCursorW           = user32DLL.NewProc("LoadCursorW")
	procTrackMouseEvent       = user32DLL.NewProc("TrackMouseEvent")
	procInvalidateRect        = user32DLL.NewProc("InvalidateRect")
	procBeginPaint            = user32DLL.NewProc("BeginPaint")
	procEndPaint              = user32DLL.NewProc("EndPaint")
	procReleaseCapture        = user32DLL.NewProc("ReleaseCapture")
	procDrawTextW             = user32DLL.NewProc("DrawTextW")
	procGetCursorPos          = user32DLL.NewProc("GetCursorPos")
	procFindWindowW           = user32DLL.NewProc("FindWindowW")
	procPostMessageW          = user32DLL.NewProc("PostMessageW")
	procSetTimer              = user32DLL.NewProc("SetTimer")
	procKillTimer             = user32DLL.NewProc("KillTimer")
	procSendMessageW          = user32DLL.NewProc("SendMessageW")

	procGetModuleHandleW = kernel32DLL.NewProc("GetModuleHandleW")

	procCreateFontW        = gdi32DLL.NewProc("CreateFontW")
	procSelectObject       = gdi32DLL.NewProc("SelectObject")
	procDeleteObject       = gdi32DLL.NewProc("DeleteObject")
	procSetBkMode          = gdi32DLL.NewProc("SetBkMode")
	procSetTextColor       = gdi32DLL.NewProc("SetTextColor")
	procCreateCompatibleDC = gdi32DLL.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32DLL.NewProc("DeleteDC")
	procCreateDIBSection   = gdi32DLL.NewProc("CreateDIBSection")
	procBitBlt             = gdi32DLL.NewProc("BitBlt")
	procGdiFlush           = gdi32DLL.NewProc("GdiFlush")
	procGetTextExtentPt    = gdi32DLL.NewProc("GetTextExtentPoint32W")
	procSaveDC             = gdi32DLL.NewProc("SaveDC")
	procRestoreDC          = gdi32DLL.NewProc("RestoreDC")
	procIntersectClipRect  = gdi32DLL.NewProc("IntersectClipRect")

	procDwmSetWindowAttribute = dwmapiDLL.NewProc("DwmSetWindowAttribute")
)

const (
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmPaint           = 0x000F
	wmEraseBkgnd      = 0x0014
	wmKeyDown         = 0x0100
	wmTimer           = 0x0113
	wmChar            = 0x0102
	wmAppExpand       = 0x8002
	wmAppRefresh      = 0x8003
	wmAppAutoCollapse = 0x8004
	timerAnim         = 2
	wmMouseMove       = 0x0200
	wmLButtonDown     = 0x0201
	wmLButtonUp       = 0x0202
	wmMouseWheel      = 0x020A
	wmMouseLeave      = 0x02A3
	wmNCLButtonDown   = 0x00A1
	htCaption         = 2

	swShowNoActivate = 4
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010
	swpNoOwnerZOrder = 0x0200

	dtCenter      = 0x0001
	dtRight       = 0x0002
	dtVCenter     = 0x0004
	dtSingleLine  = 0x0020
	dtNoPrefix    = 0x0800
	dtEndEllipsis = 0x8000

	srcCopy = 0x00CC0020

	// 常用字体族
	uiFamily   = "Microsoft YaHei UI"
	monoFamily = "Consolas"
)

var (
	iconFamily string
	winFonts   = map[winFontKey]uintptr{}
	wndProcCb  uintptr
	backbuf    backBuffer
)

type winFontKey struct {
	family string
	px     int
	weight int
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type point struct {
	X, Y int32
}

type msg struct {
	Hwnd     uintptr
	Message  uint32
	WParam   uintptr
	LParam   uintptr
	Time     uint32
	Pt       point
	LPrivate uint32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type trackMouseEvent struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

// ---------- 初始化与 DPI ----------

func initOnce() {
	// 每显示器 DPI 感知 V2（-4）；失败退回旧 API。
	if r, _, _ := procSetProcessDpiAwareCtx.Call(^uintptr(3)); r == 0 {
		procSetProcessDPIAware.Call()
	}
	iconFamily = "Segoe Fluent Icons"
	if _, err := os.Stat(filepath.Join(os.Getenv("SystemRoot"), "Fonts", "SegoeIcons.ttf")); err != nil {
		iconFamily = "Segoe MDL2 Assets"
	}
}

// ---------- 窗口 ----------

func createMainWindow(w, h int) (uintptr, error) {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	cls, err := windows.UTF16PtrFromString("PortDockWnd")
	if err != nil {
		return 0, err
	}
	if wndProcCb == 0 {
		wndProcCb = syscall.NewCallback(wndProc)
	}
	cursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   wndProcCb,
		HInstance:     hInst,
		HCursor:       cursor,
		LpszClassName: cls,
	}
	if atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		// 类已注册（理论上不会发生），继续尝试创建
	}
	title, _ := windows.UTF16PtrFromString("Port Dock")
	const (
		wsExToolWindow = 0x00000080
		wsExTopmost    = 0x00000008
		wsPopup        = 0x80000000
	)
	hwnd, _, callErr := procCreateWindowExW.Call(
		uintptr(wsExToolWindow|wsExTopmost),
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		uintptr(wsPopup),
		0, 0, uintptr(w), uintptr(h),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowExW failed: %v", callErr)
	}
	applyWin11Chrome(hwnd)
	return hwnd, nil
}

func applyWin11Chrome(hwnd uintptr) {
	pref := int32(2) // DWMWCP_ROUND
	procDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&pref)), 4)
	dark := int32(1)
	procDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
}

func showWindowNoActivate(hwnd uintptr) {
	procShowWindow.Call(hwnd, swShowNoActivate)
	procSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	procUpdateWindow.Call(hwnd)
}

func setWindowRect(hwnd uintptr, r window.Rect) {
	procSetWindowPos.Call(hwnd, 0,
		uintptr(r.X), uintptr(r.Y), uintptr(r.W), uintptr(r.H),
		swpNoZOrder|swpNoActivate|swpNoOwnerZOrder)
}

// setWindowRect 的 flags 需要 swpNoZOrder 常量
const swpNoZOrder = 0x0004

func windowRectOf(hwnd uintptr) window.Rect {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return window.Rect{X: int(r.Left), Y: int(r.Top), W: int(r.Right - r.Left), H: int(r.Bottom - r.Top)}
}

func clientRectOf(hwnd uintptr) window.Rect {
	if hwnd == 0 {
		return window.Rect{W: window.PanelW, H: window.PanelH}
	}
	var r rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return window.Rect{W: int(r.Right - r.Left), H: int(r.Bottom - r.Top)}
}

func getWorkArea(hwnd uintptr) window.Rect {
	hmon, _, _ := procMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	if hmon == 0 {
		return window.Rect{W: 1920, H: 1040}
	}
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return window.Rect{W: 1920, H: 1040}
	}
	work := window.Rect{
		X: int(mi.RcWork.Left), Y: int(mi.RcWork.Top),
		W: int(mi.RcWork.Right - mi.RcWork.Left), H: int(mi.RcWork.Bottom - mi.RcWork.Top),
	}
	if work.W <= 0 || work.H <= 0 {
		work = window.Rect{
			X: int(mi.RcMonitor.Left), Y: int(mi.RcMonitor.Top),
			W: int(mi.RcMonitor.Right - mi.RcMonitor.Left), H: int(mi.RcMonitor.Bottom - mi.RcMonitor.Top),
		}
	}
	return work
}

func invalidate(hwnd uintptr) {
	if hwnd != 0 {
		procInvalidateRect.Call(hwnd, 0, 0)
	}
}

func trackMouseLeave(hwnd uintptr) {
	tme := trackMouseEvent{CbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), DwFlags: 2, HwndTrack: hwnd}
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
}

func lparamXY(l uintptr) (int, int) {
	return int(int16(l & 0xffff)), int(int16((l >> 16) & 0xffff))
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	app := activeApp
	if app == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return r
	}
	switch message {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			app.paint(hdc)
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case wmEraseBkgnd:
		return 1
	case wmMouseMove:
		// 系统拖动模态移动循环期间（dragging=true）不处理鼠标消息，避免干扰移动
		if app.isDragging() {
			return 0
		}
		x, y := lparamXY(lParam)
		app.onMouseMove(x, y)
		return 0
	case wmMouseLeave:
		if app.isDragging() {
			return 0
		}
		app.onMouseLeave()
		return 0
	case wmLButtonDown:
		x, y := lparamXY(lParam)
		app.onMouseDown(x, y)
		return 0
	case wmLButtonUp:
		if app.isDragging() {
			return 0
		}
		x, y := lparamXY(lParam)
		app.onMouseUp(x, y)
		return 0
	case wmMouseWheel:
		delta := int(int16((wParam >> 16) & 0xffff))
		app.onWheel(delta)
		return 0
	case wmChar:
		app.onChar(rune(wParam & 0xffff))
		return 0
	case wmKeyDown:
		app.onKeyDown(wParam)
		return 0
	case wmAppExpand:
		app.onSecondInstance()
		return 0
	case wmAppRefresh:
		app.invalidate()
		return 0
	case wmAppAutoCollapse:
		app.onAutoCollapse()
		return 0
	case wmTimer:
		if wParam == timerAnim {
			app.onAnimTick()
			return 0
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		app.onDestroy()
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

// ---------- GDI 文字 ----------

func colorRef(c uint32) uint32 {
	return (c&0xFF)<<16 | (c>>8&0xFF)<<8 | (c >> 16 & 0xFF)
}

func getWinFont(family string, px, weight int) uintptr {
	if weight == 0 {
		weight = 400
	}
	k := winFontKey{family, px, weight}
	if f, ok := winFonts[k]; ok {
		return f
	}
	face, err := windows.UTF16PtrFromString(family)
	if err != nil {
		face, _ = windows.UTF16PtrFromString("Segoe UI")
	}
	h, _, _ := procCreateFontW.Call(
		uintptr(uint32(-int32(px))), 0, 0, 0,
		uintptr(weight), 0, 0, 0,
		1, // DEFAULT_CHARSET
		0, 0,
		5, // CLEARTYPE_QUALITY
		0,
		uintptr(unsafe.Pointer(face)),
	)
	winFonts[k] = h
	return h
}

// gdiText 用 GDI DrawTextW 画单行文字。align: 0 左 1 中 2 右。
func gdiText(hdc uintptr, text string, family string, px, weight int, color uint32, x, y, w, h int, align int, vcenter, ellipsis bool) {
	if hdc == 0 || text == "" || w <= 0 || h <= 0 {
		return
	}
	font := getWinFont(family, px, weight)
	if font == 0 {
		return
	}
	u, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	procSelectObject.Call(hdc, font)
	procSetBkMode.Call(hdc, 1) // TRANSPARENT
	procSetTextColor.Call(hdc, uintptr(colorRef(color)))
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	flags := uintptr(dtNoPrefix | dtSingleLine)
	switch align {
	case 1:
		flags |= dtCenter
	case 2:
		flags |= dtRight
	}
	if vcenter {
		flags |= dtVCenter
	}
	if ellipsis {
		flags |= dtEndEllipsis
	}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(u)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
}

// measureText 返回文字在指定字体下的像素宽度（用于搜索框光标定位）。
func measureText(hdc uintptr, text string, family string, px, weight int) int {
	if text == "" || hdc == 0 {
		return 0
	}
	font := getWinFont(family, px, weight)
	if font == 0 {
		return 0
	}
	u, err := windows.UTF16FromString(text)
	if err != nil {
		return 0
	}
	procSelectObject.Call(hdc, font)
	var sz struct{ Cx, Cy int32 }
	r, _, _ := procGetTextExtentPt.Call(hdc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz)))
	if r == 0 {
		return 0
	}
	return int(sz.Cx)
}

// ---------- 双缓冲 ----------

type backBuffer struct {
	dc, bmp, oldBmp uintptr
	w, h            int
}

func (b *backBuffer) ensure(hdc uintptr, w, h int) bool {
	if b.dc != 0 && b.w == w && b.h == h {
		return true
	}
	b.release()
	dc, _, _ := procCreateCompatibleDC.Call(hdc)
	if dc == 0 {
		return false
	}
	bi := bitmapInfo{}
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	bi.BmiHeader.BiWidth = int32(w)
	bi.BmiHeader.BiHeight = -int32(h) // top-down
	bi.BmiHeader.BiPlanes = 1
	// 用 24bpp DIB：32bpp DIB 的 alpha 字节为 0，DWM 合成顶层窗口时可能把整窗当作全透明。
	bi.BmiHeader.BiBitCount = 24
	bi.BmiHeader.BiCompression = 0 // BI_RGB
	var bits unsafe.Pointer
	bmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		procDeleteDC.Call(dc)
		return false
	}
	old, _, _ := procSelectObject.Call(dc, bmp)
	b.dc, b.bmp, b.oldBmp, b.w, b.h = dc, bmp, old, w, h
	return true
}

func (b *backBuffer) release() {
	if b.dc != 0 {
		procSelectObject.Call(b.dc, b.oldBmp)
		procDeleteObject.Call(b.bmp)
		procDeleteDC.Call(b.dc)
	}
	b.dc, b.bmp, b.oldBmp, b.w, b.h = 0, 0, 0, 0, 0
}
