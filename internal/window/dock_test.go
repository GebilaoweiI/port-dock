package window

import (
	"math"
	"testing"
)

var work = Rect{X: 0, Y: 0, W: 1920, H: 1040}

func TestExpandedRectAllSides(t *testing.T) {
	// right
	r := ExpandedRect(Right, work, 0.5, 340, 540)
	if r.X != 1920-340 || r.W != 340 || r.H != 540 || r.Y != (1040-540)/2 {
		t.Fatalf("right mid: %+v", r)
	}
	// left
	r = ExpandedRect(Left, work, 0.0, 340, 540)
	if r.X != 0 || r.Y != 0 {
		t.Fatalf("left top: %+v", r)
	}
	// top
	r = ExpandedRect(Top, work, 0.5, 340, 540)
	if r.Y != 0 || r.X != (1920-340)/2 {
		t.Fatalf("top mid: %+v", r)
	}
	// bottom
	r = ExpandedRect(Bottom, work, 1.0, 340, 540)
	if r.Y != 1040-540 || r.X != 1920-340 {
		t.Fatalf("bottom end: %+v", r)
	}
}

func TestWorkAreaWithOffsetAndTaskbar(t *testing.T) {
	w := Rect{X: 1920, Y: 0, W: 1920, H: 1000} // 副屏，底部 40px 任务栏
	r := ExpandedRect(Right, w, 0.5, 340, 540)
	if r.X != 1920+1920-340 || r.Y != (1000-540)/2 {
		t.Fatalf("offset work: %+v", r)
	}
	c := CollapsedRect(Right, w, 0.5, 72, 12)
	if c.X+c.W != 3840 || c.Y < 0 || c.Y+c.H > 1000 {
		t.Fatalf("collapsed outside work: %+v", c)
	}
}

func TestExpandedRectClampsPos(t *testing.T) {
	r := ExpandedRect(Right, work, 9, 340, 540)
	if r.Y != 1040-540 {
		t.Fatalf("pos>1 should clamp to bottom: %+v", r)
	}
	r = ExpandedRect(Right, work, -3, 340, 540)
	if r.Y != 0 {
		t.Fatalf("pos<0 should clamp to top: %+v", r)
	}
}

func TestCollapsedRectAnchorsToSide(t *testing.T) {
	// right 贴右边、垂直中心对齐展开窗口中心
	c := CollapsedRect(Right, work, 0.5, 72, 12)
	if c.X+c.W != work.Right() || c.W != 12 || c.H != 72 {
		t.Fatalf("right rail geometry: %+v", c)
	}
	if c.CenterY() != ExpandedRect(Right, work, 0.5, 340, 540).CenterY() {
		t.Fatalf("rail center should align with panel center: %+v", c)
	}
	// left
	c = CollapsedRect(Left, work, 0.5, 72, 12)
	if c.X != 0 || c.W != 12 {
		t.Fatalf("left rail: %+v", c)
	}
	// top
	c = CollapsedRect(Top, work, 0.5, 72, 12)
	if c.Y != 0 || c.H != 12 || c.W != 72 {
		t.Fatalf("top rail: %+v", c)
	}
	// bottom
	c = CollapsedRect(Bottom, work, 0.5, 72, 12)
	if c.Y+c.H != work.Bottom() || c.H != 12 || c.W != 72 {
		t.Fatalf("bottom rail: %+v", c)
	}
	// 极端位置不越界
	for _, pos := range []float64{0, 1} {
		for _, side := range []Side{Left, Right, Top, Bottom} {
			c := CollapsedRect(side, work, pos, 72, 12)
			if c.X < work.X || c.Y < work.Y || c.Right() > work.Right() || c.Bottom() > work.Bottom() {
				t.Fatalf("rail out of work for %s pos=%v: %+v", side, pos, c)
			}
		}
	}
}

func TestNearestSide(t *testing.T) {
	cases := []struct {
		cur  Rect
		want Side
	}{
		{Rect{X: 1900, Y: 400, W: 340, H: 540}, Right},
		{Rect{X: -300, Y: 300, W: 340, H: 540}, Left},
		{Rect{X: 700, Y: -500, W: 340, H: 540}, Top},
		{Rect{X: 700, Y: 700, W: 340, H: 540}, Bottom},
	}
	for _, c := range cases {
		if got := NearestSide(c.cur, work); got != c.want {
			t.Errorf("NearestSide(%+v)=%s want %s", c.cur, got, c.want)
		}
	}
}

func TestPosFromRectRoundTrip(t *testing.T) {
	for _, side := range []Side{Left, Right, Top, Bottom} {
		for _, pos := range []float64{0, 0.2, 0.5, 0.8, 1} {
			r := ExpandedRect(side, work, pos, 340, 540)
			got := PosFromRect(side, r, work, 340, 540)
			if math.Abs(got-pos) > 0.01 {
				t.Errorf("side=%s pos=%v roundtrip=%v", side, pos, got)
			}
		}
	}
	if p := PosFromRect(Right, Rect{X: 0, Y: 9999, W: 340, H: 540}, work, 340, 540); p != 1 {
		t.Fatalf("out-of-range should clamp to 1, got %v", p)
	}
}

func TestLerpAndEase(t *testing.T) {
	a := Rect{X: 0, Y: 0, W: 12, H: 72}
	b := Rect{X: 1580, Y: 250, W: 340, H: 540}
	if got := LerpRect(a, b, 0); got != a {
		t.Fatalf("t=0: %+v", got)
	}
	if got := LerpRect(a, b, 1); got != b {
		t.Fatalf("t=1: %+v", got)
	}
	mid := LerpRect(a, b, 0.5)
	if mid.X != 790 || mid.W != 176 {
		t.Fatalf("mid: %+v", mid)
	}
	if EaseOutCubic(0) != 0 || EaseOutCubic(1) != 1 {
		t.Fatal("ease endpoints")
	}
	prev := -1.0
	for i := 0; i <= 10; i++ {
		v := EaseOutCubic(float64(i) / 10)
		if v < prev || v > 1 {
			t.Fatalf("ease not monotonic at %d: %v", i, v)
		}
		prev = v
	}
	if EaseOutCubic(0.5) <= 0.5 {
		t.Fatal("ease-out should be past linear at midpoint")
	}
	if EaseOutCubic(-1) != 0 || EaseOutCubic(2) != 1 {
		t.Fatal("ease should clamp input")
	}
}
