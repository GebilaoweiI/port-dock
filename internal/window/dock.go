package window

import "math"

// Rect 是屏幕坐标矩形（像素）。
type Rect struct {
	X, Y, W, H int
}

func (r Rect) Right() int   { return r.X + r.W }
func (r Rect) Bottom() int  { return r.Y + r.H }
func (r Rect) CenterX() int { return r.X + r.W/2 }
func (r Rect) CenterY() int { return r.Y + r.H/2 }

// Side 是贴靠的屏幕边。
type Side string

const (
	Left   Side = "left"
	Right  Side = "right"
	Top    Side = "top"
	Bottom Side = "bottom"
)

// 面板与收起细条尺寸。
const (
	PanelW    = 340
	PanelH    = 540
	RailLong  = 72
	RailThick = 12
)

// ClampPos 把沿边位置比例夹在 [0,1]。
func ClampPos(p float64) float64 {
	if p < 0 || math.IsNaN(p) {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// ExpandedRect 计算展开态窗口矩形：贴 side 边，沿边按 pos∈[0,1] 定位并夹在工作区内。
func ExpandedRect(side Side, work Rect, pos float64, w, h int) Rect {
	p := ClampPos(pos)
	switch side {
	case Left, Right:
		maxOff := work.H - h
		if maxOff < 0 {
			maxOff = 0
		}
		y := work.Y + int(math.Round(p*float64(maxOff)))
		x := work.X
		if side == Right {
			x = work.Right() - w
		}
		return Rect{X: x, Y: y, W: w, H: h}
	case Top, Bottom:
		maxOff := work.W - w
		if maxOff < 0 {
			maxOff = 0
		}
		x := work.X + int(math.Round(p*float64(maxOff)))
		y := work.Y
		if side == Bottom {
			y = work.Bottom() - h
		}
		return Rect{X: x, Y: y, W: w, H: h}
	}
	return ExpandedRect(Right, work, pos, w, h)
}

// CollapsedRect 计算收起态细条矩形：贴 side 边，沿边位置对齐展开窗口中心，且不越出工作区。
func CollapsedRect(side Side, work Rect, pos float64, railLong, railThick int) Rect {
	exp := ExpandedRect(side, work, pos, PanelW, PanelH)
	switch side {
	case Left, Right:
		y := clampInt(exp.CenterY()-railLong/2, work.Y, work.Bottom()-railLong)
		x := work.X
		if side == Right {
			x = work.Right() - railThick
		}
		return Rect{X: x, Y: y, W: railThick, H: railLong}
	case Top, Bottom:
		x := clampInt(exp.CenterX()-railLong/2, work.X, work.Right()-railLong)
		y := work.Y
		if side == Bottom {
			y = work.Bottom() - railThick
		}
		return Rect{X: x, Y: y, W: railLong, H: railThick}
	}
	return CollapsedRect(Right, work, pos, railLong, railThick)
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// NearestSide 返回当前窗口中心距工作区四边最近的边。
func NearestSide(cur Rect, work Rect) Side {
	cx, cy := cur.CenterX(), cur.CenterY()
	best := Right
	bestDist := math.Abs(float64(work.Right() - cx))
	if d := math.Abs(float64(cx - work.X)); d < bestDist {
		best, bestDist = Left, d
	}
	if d := math.Abs(float64(cy - work.Y)); d < bestDist {
		best, bestDist = Top, d
	}
	if d := math.Abs(float64(work.Bottom() - cy)); d < bestDist {
		best = Bottom
	}
	return best
}

// PosFromRect 根据窗口当前位置反算沿边位置比例。
func PosFromRect(side Side, cur Rect, work Rect, w, h int) float64 {
	switch side {
	case Left, Right:
		maxOff := work.H - h
		if maxOff <= 0 {
			return 0
		}
		return ClampPos(float64(cur.Y-work.Y) / float64(maxOff))
	case Top, Bottom:
		maxOff := work.W - w
		if maxOff <= 0 {
			return 0
		}
		return ClampPos(float64(cur.X-work.X) / float64(maxOff))
	}
	return 0
}

// LerpRect 线性插值两个矩形（四舍五入）。
func LerpRect(a, b Rect, t float64) Rect {
	l := func(x, y int) int { return int(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return Rect{X: l(a.X, b.X), Y: l(a.Y, b.Y), W: l(a.W, b.W), H: l(a.H, b.H)}
}

// EaseOutCubic 缓出曲线，输入夹在 [0,1]。
func EaseOutCubic(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	u := 1 - t
	return 1 - u*u*u
}
