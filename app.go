package main

import (
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"portdock/internal/discovery"
	"portdock/internal/model"
	"portdock/internal/monitor"
	"portdock/internal/store"
	"portdock/internal/window"
)

type sinkFunc func(model.Event) error

func (f sinkFunc) AppendEvent(e model.Event) error { return f(e) }

// App 聚合监测循环、窗口状态与交互逻辑。
type App struct {
	mu       sync.Mutex
	hwnd     uintptr
	version  string
	dataDir  string
	settings model.Settings
	mon      *monitor.Monitor

	work window.Rect
	side window.Side
	pos  float64

	collapsed   bool
	animatingTo string // "" | "expanded" | "collapsed"
	hovered     bool
	tracking    bool
	dragging    bool
	leftAt      time.Time

	view         int // 0 服务 1 事件 2 设置
	searchActive bool
	searchText   string
	expandedKey  string
	scrollSvc    int
	scrollEvt    int
	scrollSet    int
	hover        hitRef

	refreshCh    chan struct{}
	pressed      hitRef
	pressedValid bool

	// 窗口动画状态：只在 UI 线程读写，由定时器逐帧推进（不做跨线程 SetWindowPos，避免与拖动/消息循环死锁）。
	animActive bool
	animFrom   window.Rect
	animTarget window.Rect
	animMode   string
	animStart  time.Time
	animDur    time.Duration
}

var activeApp *App

func newApp(dir, version string) *App {
	settings := store.LoadSettings(dir)
	history := store.LoadEvents(dir, 500)
	col := discovery.NewCollector()
	mon := monitor.New(monitor.Config{
		Collector:     col,
		Sink:          sinkFunc(func(e model.Event) error { return store.AppendEvent(dir, e) }),
		Ignored:       settings.Ignored,
		SystemRoot:    os.Getenv("SystemRoot"),
		MaxEvents:     500,
		InitialEvents: history,
	})
	a := &App{
		version:   version,
		dataDir:   dir,
		settings:  settings,
		mon:       mon,
		side:      window.Side(settings.Side),
		pos:       settings.Pos,
		leftAt:    time.Now(),
		refreshCh: make(chan struct{}, 1),
	}
	if a.side != window.Left && a.side != window.Right && a.side != window.Top && a.side != window.Bottom {
		a.side = window.Right
	}
	mon.Step() // 初始快照，仅建立基线不产生事件
	return a
}

// initWindow 创建隐藏窗口并按配置贴着屏幕边定位。
func (a *App) initWindow() error {
	hwnd, err := createMainWindow(panelW, panelH)
	if err != nil {
		return err
	}
	a.hwnd = hwnd
	activeApp = a
	a.work = getWorkArea(hwnd)
	rect := window.ExpandedRect(a.side, a.work, a.pos, panelW, panelH)
	setWindowRect(hwnd, rect)
	return nil
}

func (a *App) startLoops() {
	go a.poller()
	go a.autoCollapser()
}

func (a *App) invalidate() {
	if a.hwnd != 0 {
		invalidate(a.hwnd)
	}
}

// ---------- 动画 ----------

// animateTo 启动窗口矩形动画。必须在 UI 线程调用；后续帧由 WM_TIMER 在 UI 线程推进。
func (a *App) animateTo(target window.Rect, mode string) {
	from := windowRectOf(a.hwnd)
	a.mu.Lock()
	if a.dragging {
		a.mu.Unlock()
		return
	}
	a.animFrom = from
	a.animTarget = target
	a.animMode = mode
	a.animStart = time.Now()
	a.animDur = 170 * time.Millisecond
	a.animActive = true
	a.animatingTo = mode
	a.mu.Unlock()
	procSetTimer.Call(a.hwnd, timerAnim, 12, 0)
}

// cancelAnim 取消进行中的窗口动画（UI 线程调用）。
func (a *App) cancelAnim() {
	a.mu.Lock()
	wasActive := a.animActive
	a.animActive = false
	a.animatingTo = ""
	a.mu.Unlock()
	if wasActive {
		procKillTimer.Call(a.hwnd, timerAnim)
	}
}

// onAnimTick 由 WM_TIMER 在 UI 线程调用，缓出到目标矩形。
func (a *App) onAnimTick() {
	a.mu.Lock()
	if !a.animActive {
		a.mu.Unlock()
		procKillTimer.Call(a.hwnd, timerAnim)
		return
	}
	if a.dragging {
		// 拖动模态循环期间定时器消息仍会被派发：此时绝不能调 SetWindowPos，直接暂停动画。
		a.animActive = false
		a.animatingTo = ""
		a.mu.Unlock()
		procKillTimer.Call(a.hwnd, timerAnim)
		return
	}
	from, target, mode, start, dur := a.animFrom, a.animTarget, a.animMode, a.animStart, a.animDur
	t := float64(time.Since(start)) / float64(dur)
	done := t >= 1
	r := target
	if !done {
		r = window.LerpRect(from, target, window.EaseOutCubic(t))
	} else {
		a.animActive = false
		a.animatingTo = ""
		a.collapsed = mode == "collapsed"
	}
	a.mu.Unlock()
	setWindowRect(a.hwnd, r)
	a.invalidate()
	if done {
		procKillTimer.Call(a.hwnd, timerAnim)
	}
}

func (a *App) expand() {
	a.mu.Lock()
	if a.dragging || (!a.collapsed && a.animatingTo != "collapsed") {
		a.mu.Unlock()
		return
	}
	a.collapsed = false
	a.hovered = true
	a.leftAt = time.Time{}
	target := window.ExpandedRect(a.side, a.work, a.pos, panelW, panelH)
	a.mu.Unlock()
	a.animateTo(target, "expanded")
	a.invalidate()
}

func (a *App) collapse() {
	a.mu.Lock()
	if a.dragging || a.collapsed || a.animatingTo == "collapsed" {
		a.mu.Unlock()
		return
	}
	target := window.CollapsedRect(a.side, a.work, a.pos, window.RailLong, window.RailThick)
	a.mu.Unlock()
	a.animateTo(target, "collapsed")
}

func (a *App) autoCollapser() {
	t := time.NewTicker(80 * time.Millisecond)
	defer t.Stop()
	for range t.C {
		// 轮询真实光标位置判断是否离开：比单次 TrackMouseEvent 更稳，窗口动画/拖动期间也不丢状态。
		var pos point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pos)))
		cx, cy := int(pos.X), int(pos.Y)
		a.mu.Lock()
		hwnd := a.hwnd
		inside := false
		if hwnd != 0 && !a.collapsed {
			r := windowRectOf(hwnd)
			inside = cx >= r.X-2 && cx < r.Right()+2 && cy >= r.Y-2 && cy < r.Bottom()+2
		}
		if inside && !a.dragging {
			a.hovered = true
			a.leftAt = time.Time{}
		} else if a.hovered && !a.dragging {
			a.hovered = false
			a.leftAt = time.Now()
		}
		should := !a.collapsed && a.animatingTo == "" && !a.settings.Pinned &&
			!a.hovered && !a.dragging && !a.searchActive && !inside &&
			!a.leftAt.IsZero() && time.Since(a.leftAt) >= 1500*time.Millisecond
		a.mu.Unlock()
		if should {
			// 切回 UI 线程复核并执行收起
			procPostMessageW.Call(hwnd, wmAppAutoCollapse, 0, 0)
		}
	}
}

// onAutoCollapse 在 UI 线程复核条件后执行收起。
func (a *App) onAutoCollapse() {
	a.mu.Lock()
	ok := !a.collapsed && a.animatingTo == "" && !a.settings.Pinned &&
		!a.hovered && !a.dragging && !a.searchActive && !a.leftAt.IsZero() &&
		time.Since(a.leftAt) >= 1500*time.Millisecond
	a.mu.Unlock()
	if !ok {
		return
	}
	var pos point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pos)))
	r := windowRectOf(a.hwnd)
	cx, cy := int(pos.X), int(pos.Y)
	if cx >= r.X-2 && cx < r.Right()+2 && cy >= r.Y-2 && cy < r.Bottom()+2 {
		return
	}
	a.collapse()
}

// ---------- 数据轮询 ----------

func (a *App) poller() {
	for {
		a.mu.Lock()
		sec := a.settings.RefreshSeconds
		a.mu.Unlock()
		if sec < 1 {
			sec = 2
		}
		timer := time.NewTimer(time.Duration(sec) * time.Second)
		select {
		case <-timer.C:
		case <-a.refreshCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		a.mon.Step()
		procPostMessageW.Call(a.hwnd, wmAppRefresh, 0, 0)
	}
}

func (a *App) requestRefresh() {
	select {
	case a.refreshCh <- struct{}{}:
	default:
	}
}

// ---------- 鼠标 / 键盘 ----------

func (a *App) onMouseMove(x, y int) {
	a.mu.Lock()
	needTrack := !a.tracking
	a.tracking = true
	a.hovered = true
	a.leftAt = time.Time{}
	collapsed := a.collapsed
	animCollapsing := a.animatingTo == "collapsed"
	a.mu.Unlock()
	if needTrack {
		trackMouseLeave(a.hwnd)
	}
	if collapsed || animCollapsing {
		a.expand()
	}
	f := a.buildFrame()
	h := f.hitTest(x, y)
	a.mu.Lock()
	changed := a.hover != h
	a.hover = h
	a.mu.Unlock()
	if changed {
		a.invalidate()
	}
}

func (a *App) onMouseLeave() {
	a.mu.Lock()
	a.tracking = false
	a.hovered = false
	a.hover = hitRef{}
	if a.leftAt.IsZero() {
		a.leftAt = time.Now()
	}
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) onMouseDown(x, y int) {
	a.mu.Lock()
	needExpand := a.collapsed || a.animatingTo == "collapsed"
	a.mu.Unlock()
	if needExpand {
		a.expand()
		return
	}
	f := a.buildFrame()
	h := f.hitTest(x, y)
	if h.kind == hitHeader {
		// 按住标题区域直接进入系统拖动
		a.mu.Lock()
		hadSearch := a.searchActive
		a.searchActive = false
		a.pressedValid = false
		a.mu.Unlock()
		if hadSearch {
			a.invalidate()
		}
		a.beginDrag()
		return
	}
	if h.kind != hitNone {
		a.mu.Lock()
		a.pressed = h
		a.pressedValid = true
		a.mu.Unlock()
	}
}

func (a *App) onMouseUp(x, y int) {
	a.mu.Lock()
	valid := a.pressedValid
	pressed := a.pressed
	a.pressedValid = false
	a.mu.Unlock()
	f := a.buildFrame()
	h := f.hitTest(x, y)
	if valid && h == pressed {
		a.performHit(h)
		return
	}
	if !valid && h.kind == hitNone {
		// 点击空白处结束搜索输入
		a.mu.Lock()
		had := a.searchActive
		a.searchActive = false
		a.mu.Unlock()
		if had {
			a.invalidate()
		}
	}
}

func (a *App) performHit(h hitRef) {
	switch h.kind {
	case hitPin:
		a.mu.Lock()
		a.settings.Pinned = !a.settings.Pinned
		a.settings.Side = string(a.side)
		a.settings.Pos = a.pos
		a.leftAt = time.Now()
		s := a.settings
		a.mu.Unlock()
		_ = store.SaveSettings(a.dataDir, s)
		a.invalidate()
	case hitGear:
		a.mu.Lock()
		if a.view == 2 {
			a.view = 0
		} else {
			a.view = 2
			a.searchActive = false
			a.expandedKey = ""
			a.scrollSet = 0
		}
		a.mu.Unlock()
		a.invalidate()
	case hitClose:
		a.quit()
	case hitBack:
		a.mu.Lock()
		a.view = 0
		a.mu.Unlock()
		a.invalidate()
	case hitTabServices:
		a.mu.Lock()
		a.view = 0
		a.expandedKey = ""
		a.mu.Unlock()
		a.invalidate()
	case hitTabEvents:
		a.mu.Lock()
		a.view = 1
		a.expandedKey = ""
		a.mu.Unlock()
		a.invalidate()
	case hitRefresh:
		a.requestRefresh()
	case hitSearch:
		a.mu.Lock()
		a.searchActive = true
		a.mu.Unlock()
		a.invalidate()
	case hitSearchClear:
		a.mu.Lock()
		a.searchText = ""
		a.scrollSvc, a.scrollEvt = 0, 0
		a.mu.Unlock()
		a.invalidate()
	case hitRow:
		a.mu.Lock()
		if a.expandedKey == h.key {
			a.expandedKey = ""
		} else {
			a.expandedKey = h.key
		}
		a.mu.Unlock()
		a.invalidate()
	case hitIgnore:
		a.ignoreByKey(h.key)
	case hitUnignore:
		a.unignore(h.key)
	case hitHeader:
		a.mu.Lock()
		hadSearch := a.searchActive
		a.searchActive = false
		a.mu.Unlock()
		if hadSearch {
			a.invalidate()
		}
		a.beginDrag()
	default:
		a.mu.Lock()
		had := a.searchActive
		a.searchActive = false
		a.mu.Unlock()
		if had {
			a.invalidate()
		}
	}
}

// beginDrag 使用系统窗口拖动：进入模态移动循环前先取消动画并杀掉动画定时器，
// 这样拖动期间不会再有 SetWindowPos 与系统移动循环冲突。
func (a *App) beginDrag() {
	a.cancelAnim()
	a.mu.Lock()
	a.dragging = true
	a.mu.Unlock()
	procReleaseCapture.Call()
	procSendMessageW.Call(a.hwnd, wmNCLButtonDown, htCaption, 0) // 阻塞直到松开鼠标
	a.mu.Lock()
	a.dragging = false
	a.mu.Unlock()
	a.finishDrag(windowRectOf(a.hwnd))
}

func (a *App) isDragging() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dragging
}

func (a *App) finishDrag(cur window.Rect) {
	work := getWorkArea(a.hwnd)
	side := window.NearestSide(cur, work)
	pos := window.PosFromRect(side, cur, work, panelW, panelH)
	target := window.ExpandedRect(side, work, pos, panelW, panelH)
	a.mu.Lock()
	a.side = side
	a.pos = pos
	a.work = work
	a.settings.Side = string(side)
	a.settings.Pos = pos
	a.hovered = true
	a.leftAt = time.Time{}
	s := a.settings
	a.mu.Unlock()
	_ = store.SaveSettings(a.dataDir, s)
	a.animateTo(target, "expanded")
	a.invalidate()
}

func (a *App) onWheel(delta int) {
	if delta == 0 {
		return
	}
	notches := delta / 120
	if notches == 0 {
		if delta > 0 {
			notches = 1
		} else {
			notches = -1
		}
	}
	step := -54 * notches
	f := a.buildFrame()
	a.mu.Lock()
	switch a.view {
	case 0:
		a.scrollSvc = clampInt(a.scrollSvc+step, 0, f.maxScroll)
	case 1:
		a.scrollEvt = clampInt(a.scrollEvt+step, 0, f.maxScroll)
	default:
		a.scrollSet = clampInt(a.scrollSet+step, 0, f.maxScroll)
	}
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) onChar(r rune) {
	a.mu.Lock()
	if a.view == 2 || a.collapsed {
		a.mu.Unlock()
		return
	}
	switch r {
	case 27: // Esc：清空并退出搜索
		a.searchActive = false
		a.searchText = ""
		a.scrollSvc, a.scrollEvt = 0, 0
		a.mu.Unlock()
		a.invalidate()
		return
	case 13: // Enter：保留过滤词结束输入
		a.searchActive = false
		a.mu.Unlock()
		a.invalidate()
		return
	case 8: // Backspace
		if a.searchText != "" {
			rs := []rune(a.searchText)
			a.searchText = string(rs[:len(rs)-1])
			a.scrollSvc, a.scrollEvt = 0, 0
		}
		a.mu.Unlock()
		a.invalidate()
		return
	}
	if r < 32 || r == 127 {
		a.mu.Unlock()
		return
	}
	if !a.searchActive {
		// 未点搜索框时直接键入，自动进入搜索
		a.searchActive = true
		a.searchText = ""
	}
	if len([]rune(a.searchText)) < 48 {
		a.searchText += string(r)
		a.scrollSvc, a.scrollEvt = 0, 0
	}
	a.mu.Unlock()
	a.invalidate()
}

func (a *App) onKeyDown(vk uintptr) {
	switch vk {
	case 0x1B: // Esc
		a.mu.Lock()
		changed := a.searchActive || a.searchText != ""
		a.searchActive = false
		a.searchText = ""
		a.scrollSvc, a.scrollEvt = 0, 0
		a.mu.Unlock()
		if changed {
			a.invalidate()
		}
	case 0x74: // F5 立即刷新
		a.requestRefresh()
	}
}

// ---------- 忽略名单 ----------

func (a *App) ignoreByKey(key string) {
	entry := ""
	for _, s := range a.mon.Services() {
		if s.Key == key {
			entry = strings.TrimSpace(s.Exe)
			if entry == "" {
				entry = strings.TrimSpace(s.Process)
			}
			break
		}
	}
	if entry == "" {
		return
	}
	a.mu.Lock()
	exists := false
	for _, e := range a.settings.Ignored {
		if strings.EqualFold(strings.TrimSpace(e), entry) {
			exists = true
			break
		}
	}
	if !exists {
		a.settings.Ignored = append(a.settings.Ignored, entry)
	}
	if a.expandedKey == key {
		a.expandedKey = ""
	}
	ignored := append([]string{}, a.settings.Ignored...)
	s := a.settings
	a.mu.Unlock()
	a.mon.SetIgnored(ignored)
	_ = store.SaveSettings(a.dataDir, s)
	a.requestRefresh()
	a.invalidate()
}

func (a *App) unignore(entry string) {
	a.mu.Lock()
	kept := make([]string, 0, len(a.settings.Ignored))
	for _, e := range a.settings.Ignored {
		if !strings.EqualFold(strings.TrimSpace(e), strings.TrimSpace(entry)) {
			kept = append(kept, e)
		}
	}
	a.settings.Ignored = kept
	ignored := append([]string{}, kept...)
	s := a.settings
	a.mu.Unlock()
	a.mon.SetIgnored(ignored)
	_ = store.SaveSettings(a.dataDir, s)
	a.requestRefresh()
	a.invalidate()
}

// ---------- 退出 / 生命周期 ----------

func (a *App) persistWindowState() {
	a.mu.Lock()
	a.settings.Side = string(a.side)
	a.settings.Pos = a.pos
	s := a.settings
	a.mu.Unlock()
	_ = store.SaveSettings(a.dataDir, s)
}

func (a *App) quit() {
	a.persistWindowState()
	if a.hwnd != 0 {
		procDestroyWindow.Call(a.hwnd)
	}
}

func (a *App) onDestroy() {
	a.persistWindowState()
	backbuf.release()
}

func (a *App) onSecondInstance() {
	a.mu.Lock()
	need := a.collapsed || a.animatingTo == "collapsed"
	a.mu.Unlock()
	if need {
		a.expand()
	} else {
		a.invalidate()
	}
}
