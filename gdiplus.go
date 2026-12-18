package main

import (
	"fmt"
	"math"
	"unsafe"

	"golang.org/x/sys/windows"
)

// GDI+ 只用于抗锯齿形状（圆角矩形、圆形、渐变、路径），
// 全部选用整数/指针参数的 flat API，避免 x64 浮点寄存器传参问题。
// 文字统一走 GDI DrawTextW（ClearType 清晰、内建省略号）。

var (
	gdiplusDLL = windows.NewLazySystemDLL("gdiplus.dll")

	procGdiplusStartup   = gdiplusDLL.NewProc("GdiplusStartup")
	procGdiplusShutdown  = gdiplusDLL.NewProc("GdiplusShutdown")
	procCreateFromHDC    = gdiplusDLL.NewProc("GdipCreateFromHDC")
	procDeleteGraphics   = gdiplusDLL.NewProc("GdipDeleteGraphics")
	procSetSmoothingMode = gdiplusDLL.NewProc("GdipSetSmoothingMode")
	procSetPixelOffset   = gdiplusDLL.NewProc("GdipSetPixelOffsetMode")
	procCreateSolidFill  = gdiplusDLL.NewProc("GdipCreateSolidFill")
	procDeleteBrush      = gdiplusDLL.NewProc("GdipDeleteBrush")
	procFillRectangleI   = gdiplusDLL.NewProc("GdipFillRectangleI")
	procFillEllipseI     = gdiplusDLL.NewProc("GdipFillEllipseI")
	procCreatePath2      = gdiplusDLL.NewProc("GdipCreatePath2")
	procFillPath         = gdiplusDLL.NewProc("GdipFillPath")
	procDeletePath       = gdiplusDLL.NewProc("GdipDeletePath")
	procCreateLineBrushI = gdiplusDLL.NewProc("GdipCreateLineBrushI")
	procSetClipRectI     = gdiplusDLL.NewProc("GdipSetClipRectI")
	procResetClip        = gdiplusDLL.NewProc("GdipResetClip")
	procFlushGraphics    = gdiplusDLL.NewProc("GdipFlush")
)

const (
	smoothingModeAntiAlias = 4
	pixelOffsetModeHQ      = 2
	fillModeWinding        = 1
)

type gdipStartupInput struct {
	Version                 uint32
	DebugEventCallback      uintptr
	SuppressBackgroundThred uint8
	SuppressExternalCodecs  uint8
}

type gdipPoint struct {
	X, Y int32
}

type gdipPointF struct {
	X, Y float32
}

var (
	gpToken uintptr
	gpReady bool
	brushes = map[uint32]uintptr{}
)

func argb(r, g, b uint8) uint32 {
	return 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func withAlpha(c uint32, a uint8) uint32 {
	return (c & 0x00FFFFFF) | uint32(a)<<24
}

// initGdiplus 启动 GDI+；失败时图形层退化为纯 GDI 矩形填充（不崩）。
func initGdiplus() error {
	if gpReady {
		return nil
	}
	if err := gdiplusDLL.Load(); err != nil {
		return err
	}
	in := gdipStartupInput{Version: 1}
	var out uintptr
	r, _, _ := procGdiplusStartup.Call(uintptr(unsafe.Pointer(&gpToken)), uintptr(unsafe.Pointer(&in)), 0)
	_ = out
	if r != 0 {
		return fmt.Errorf("GdiplusStartup failed: %d", r)
	}
	gpReady = true
	return nil
}

func shutdownGdiplus() {
	if gpReady {
		procGdiplusShutdown.Call(gpToken)
		gpReady = false
	}
}

func newGraphics(hdc uintptr) uintptr {
	if !gpReady {
		return 0
	}
	var g uintptr
	r, _, _ := procCreateFromHDC.Call(hdc, uintptr(unsafe.Pointer(&g)))
	if r != 0 || g == 0 {
		return 0
	}
	procSetSmoothingMode.Call(g, smoothingModeAntiAlias)
	procSetPixelOffset.Call(g, pixelOffsetModeHQ)
	return g
}

func deleteGraphics(g uintptr) {
	if g != 0 {
		procFlushGraphics.Call(g, 0) // FlushIntentionSync = 0
		procDeleteGraphics.Call(g)
	}
}

func solidBrush(color uint32) uintptr {
	if b, ok := brushes[color]; ok {
		return b
	}
	if !gpReady {
		return 0
	}
	var b uintptr
	r, _, _ := procCreateSolidFill.Call(uintptr(color), uintptr(unsafe.Pointer(&b)))
	if r != 0 || b == 0 {
		return 0
	}
	brushes[color] = b
	return b
}

func fillRect(g uintptr, x, y, w, h int, color uint32) {
	if g == 0 || w <= 0 || h <= 0 {
		return
	}
	if b := solidBrush(color); b != 0 {
		procFillRectangleI.Call(g, b, uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(w)), uintptr(int32(h)))
	}
}

func fillCircle(g uintptr, cx, cy, r int, color uint32) {
	if g == 0 || r <= 0 {
		return
	}
	if b := solidBrush(color); b != 0 {
		procFillEllipseI.Call(g, b, uintptr(int32(cx-r)), uintptr(int32(cy-r)), uintptr(int32(2*r)), uintptr(int32(2*r)))
	}
}

// fillGradientRectV 垂直渐变填充（top→bottom）。
func fillGradientRectV(g uintptr, x, y, w, h int, top, bottom uint32) {
	if g == 0 || w <= 0 || h <= 0 {
		return
	}
	p1 := gdipPoint{int32(x), int32(y)}
	p2 := gdipPoint{int32(x), int32(y + h)}
	var brush uintptr
	r, _, _ := procCreateLineBrushI.Call(
		uintptr(unsafe.Pointer(&p1)), uintptr(unsafe.Pointer(&p2)),
		uintptr(top), uintptr(bottom), 0, uintptr(unsafe.Pointer(&brush)),
	)
	if r != 0 || brush == 0 {
		fillRect(g, x, y, w, h, top)
		return
	}
	procFillRectangleI.Call(g, brush, uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(w)), uintptr(int32(h)))
	procDeleteBrush.Call(brush)
}

// fillRoundRect 抗锯齿圆角矩形；失败时退回普通矩形。
func fillRoundRect(g uintptr, x, y, w, h, radius int, color uint32) {
	if g == 0 || w <= 0 || h <= 0 {
		return
	}
	if radius <= 0 {
		fillRect(g, x, y, w, h, color)
		return
	}
	b := solidBrush(color)
	if b == 0 {
		return
	}
	path := roundRectPath(x, y, w, h, radius)
	if path == 0 {
		fillRect(g, x, y, w, h, color)
		return
	}
	procFillPath.Call(g, b, path)
	procDeletePath.Call(path)
}

// fillRoundRectBorder 画 border 色外框，再叠内层底色，得到 1px 圆角描边效果。
func fillRoundRectBorder(g uintptr, x, y, w, h, radius int, border, fill uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	fillRoundRect(g, x, y, w, h, radius, border)
	ir := radius - 1
	if ir < 0 {
		ir = 0
	}
	fillRoundRect(g, x+1, y+1, w-2, h-2, ir, fill)
}

func roundRectPath(x, y, w, h, r int) uintptr {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r <= 0 {
		return 0
	}
	const seg = 5
	pts := make([]gdipPointF, 0, 4*(seg+1))
	rf := float32(r)
	addArc := func(cx, cy float32, startDeg float32) {
		for i := 0; i <= seg; i++ {
			a := (startDeg + 90*float32(i)/seg) * math.Pi / 180
			pts = append(pts, gdipPointF{X: cx + rf*float32(math.Cos(float64(a))), Y: cy + rf*float32(math.Sin(float64(a)))})
		}
	}
	addArc(float32(x)+rf, float32(y)+rf, 180)   // 左上
	addArc(float32(x+w)-rf, float32(y)+rf, 270) // 右上
	addArc(float32(x+w)-rf, float32(y+h)-rf, 0) // 右下
	addArc(float32(x)+rf, float32(y+h)-rf, 90)  // 左下
	types := make([]byte, len(pts))
	types[0] = 0 // PathPointTypeStart
	for i := 1; i < len(types); i++ {
		types[i] = 1 // PathPointTypeLine
	}
	types[len(types)-1] |= 0x80 // CloseSubpath
	var path uintptr
	res, _, _ := procCreatePath2.Call(
		uintptr(unsafe.Pointer(&pts[0])), uintptr(unsafe.Pointer(&types[0])),
		uintptr(len(pts)), fillModeWinding, uintptr(unsafe.Pointer(&path)),
	)
	if res != 0 || path == 0 {
		return 0
	}
	return path
}

func clipRect(g uintptr, x, y, w, h int) {
	if g == 0 {
		return
	}
	procSetClipRectI.Call(g, uintptr(int32(x)), uintptr(int32(y)), uintptr(int32(w)), uintptr(int32(h)), 1) // Intersect
}

func resetClip(g uintptr) {
	if g != 0 {
		procResetClip.Call(g)
	}
}
