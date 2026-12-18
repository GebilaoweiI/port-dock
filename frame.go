package main

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"portdock/internal/model"
	"portdock/internal/window"
)

type hitKind int

const (
	hitNone hitKind = iota
	hitHeader
	hitPin
	hitGear
	hitClose
	hitRefresh
	hitSearch
	hitSearchClear
	hitTabServices
	hitTabEvents
	hitRow
	hitIgnore
	hitUnignore
	hitBack
)

type hitRef struct {
	kind hitKind
	key  string
}

type hitRegion struct {
	kind hitKind
	key  string
	r    window.Rect
}

type svcRowLayout struct {
	svc       model.Service
	card      window.Rect
	expanded  bool
	detailTop int
	ignoreBtn window.Rect
}

type evtRowLayout struct {
	ev   model.Event
	card window.Rect
}

type ignRowLayout struct {
	entry string
	card  window.Rect
	btn   window.Rect
}

// 逻辑布局常量（面板展开态 340×540）。
const (
	panelW      = 340
	panelH      = 540
	cardX       = 12
	cardW       = 316
	listTop     = 168
	listBottom  = 528
	svcRowH     = 56
	svcDetailH  = 98
	evtRowH     = 48
	rowGap      = 6
	settingsTop = 60
	settingsBot = 528
)

type frame struct {
	mode     int // 0 panel, 1 rail
	railSide window.Side
	cw, ch   int // 实际客户区尺寸（双缓冲大小）

	view         int
	pinned       bool
	searchActive bool
	searchText   string
	expandedKey  string
	hasQuery     bool
	totalSvcs    int
	services     []model.Service
	events       []model.Event // 新的在前，已过滤
	ignored      []string
	updated      time.Time
	version      string
	dataDir      string
	hover        hitRef
	scrollVal    int
	maxScroll    int

	headerRect, pinRect, gearRect, closeRect, refreshRect window.Rect
	searchRect, searchClearRect                           window.Rect
	tabSvcRect, tabEvtRect                                window.Rect
	listClip                                              window.Rect

	svcRows []svcRowLayout
	evtRows []evtRowLayout
	ignRows []ignRowLayout

	// 设置页布局（已含滚动偏移）
	settingsBack   window.Rect
	settingsSecY   int
	settingsEmptyY int
	settingsNotesY [4]int
	settingsDirY   int
	settingsPathY  int
	settingsVerY   int
	settingsTitleY int

	hits []hitRegion
}

func (f *frame) hitTest(x, y int) hitRef {
	for _, h := range f.hits {
		if x >= h.r.X && x < h.r.Right() && y >= h.r.Y && y < h.r.Bottom() {
			return hitRef{kind: h.kind, key: h.key}
		}
	}
	return hitRef{}
}

func clipTo(r, clip window.Rect) (window.Rect, bool) {
	x1, y1 := maxInt(r.X, clip.X), maxInt(r.Y, clip.Y)
	x2, y2 := minInt(r.Right(), clip.Right()), minInt(r.Bottom(), clip.Bottom())
	if x2 <= x1 || y2 <= y1 {
		return window.Rect{}, false
	}
	return window.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}, true
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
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

func (a *App) buildFrame() *frame {
	a.mu.Lock()
	defer a.mu.Unlock()

	svcAll := a.mon.Services()
	evAll := a.mon.Events()
	evNewest := make([]model.Event, 0, len(evAll))
	for i := len(evAll) - 1; i >= 0; i-- {
		evNewest = append(evNewest, evAll[i])
	}

	f := &frame{
		view:         a.view,
		pinned:       a.settings.Pinned,
		searchActive: a.searchActive,
		searchText:   a.searchText,
		expandedKey:  a.expandedKey,
		ignored:      append([]string{}, a.settings.Ignored...),
		updated:      a.mon.LastUpdated(),
		version:      a.version,
		dataDir:      a.dataDir,
		hover:        a.hover,
		totalSvcs:    len(svcAll),
	}
	q := strings.ToLower(strings.TrimSpace(a.searchText))
	f.hasQuery = q != ""
	for _, s := range svcAll {
		if q == "" || svcMatches(s, q) {
			f.services = append(f.services, s)
		}
	}
	for _, e := range evNewest {
		if q == "" || evtMatches(e, q) {
			f.events = append(f.events, e)
		}
	}

	if a.collapsed {
		f.mode = 1
		f.railSide = a.side
		if a.side == window.Top || a.side == window.Bottom {
			f.cw, f.ch = window.RailLong, window.RailThick
		} else {
			f.cw, f.ch = window.RailThick, window.RailLong
		}
		return f
	}
	if cr := clientRectOf(a.hwnd); cr.W > 0 && cr.H > 0 {
		f.cw, f.ch = cr.W, cr.H
	} else {
		f.cw, f.ch = panelW, panelH
	}

	f.pinRect = window.Rect{X: 232, Y: 14, W: 28, H: 28}
	f.gearRect = window.Rect{X: 264, Y: 14, W: 28, H: 28}
	f.closeRect = window.Rect{X: 296, Y: 14, W: 28, H: 28}
	f.headerRect = window.Rect{X: 0, Y: 0, W: panelW, H: 56}
	f.hits = append(f.hits,
		hitRegion{hitPin, "", f.pinRect},
		hitRegion{hitGear, "", f.gearRect},
		hitRegion{hitClose, "", f.closeRect},
		hitRegion{hitHeader, "", f.headerRect},
	)

	if a.view == 2 {
		a.layoutSettings(f)
		return f
	}

	f.refreshRect = window.Rect{X: 300, Y: 62, W: 24, H: 24}
	f.searchRect = window.Rect{X: 16, Y: 92, W: 308, H: 32}
	f.tabSvcRect = window.Rect{X: 16, Y: 130, W: 84, H: 26}
	f.tabEvtRect = window.Rect{X: 108, Y: 130, W: 84, H: 26}
	f.listClip = window.Rect{X: 0, Y: listTop, W: panelW, H: listBottom - listTop}
	f.hits = append(f.hits,
		hitRegion{hitRefresh, "", f.refreshRect},
		hitRegion{hitSearch, "", f.searchRect},
		hitRegion{hitTabServices, "", f.tabSvcRect},
		hitRegion{hitTabEvents, "", f.tabEvtRect},
	)
	if a.searchText != "" {
		f.searchClearRect = window.Rect{X: 292, Y: 96, W: 24, H: 24}
		f.hits = append(f.hits, hitRegion{hitSearchClear, "", f.searchClearRect})
	}
	if a.view == 0 {
		a.layoutServices(f)
	} else {
		a.layoutEvents(f)
	}
	return f
}

func (a *App) layoutServices(f *frame) {
	viewportH := listBottom - listTop
	total := 0
	for _, s := range f.services {
		h := svcRowH
		if s.Key == f.expandedKey {
			h += svcDetailH
		}
		total += h + rowGap
	}
	if total > 0 {
		total -= rowGap
	}
	total += 12
	maxScroll := maxInt(0, total-viewportH)
	scroll := clampInt(a.scrollSvc, 0, maxScroll)
	a.scrollSvc = scroll
	f.scrollVal, f.maxScroll = scroll, maxScroll

	y := listTop - scroll
	for _, s := range f.services {
		exp := s.Key == f.expandedKey
		h := svcRowH
		if exp {
			h += svcDetailH
		}
		detailTop := y + svcRowH
		card := window.Rect{X: cardX, Y: y, W: cardW, H: h}
		ignore := window.Rect{}
		row := svcRowLayout{svc: s, card: card, expanded: exp, detailTop: detailTop}
		if exp {
			ignore = window.Rect{X: cardX + 220, Y: detailTop + 68, W: 84, H: 22}
			row.ignoreBtn = ignore
		}
		f.svcRows = append(f.svcRows, row)
		head := window.Rect{X: card.X, Y: card.Y, W: card.W, H: svcRowH}
		if r, ok := clipTo(head, f.listClip); ok {
			f.hits = append(f.hits, hitRegion{hitRow, s.Key, r})
		}
		if exp {
			if r, ok := clipTo(ignore, f.listClip); ok {
				f.hits = append(f.hits, hitRegion{hitIgnore, s.Key, r})
			}
		}
		y += h + rowGap
	}
}

func (a *App) layoutEvents(f *frame) {
	viewportH := listBottom - listTop
	total := 0
	if n := len(f.events); n > 0 {
		total = n*evtRowH + (n-1)*rowGap + 12
	}
	maxScroll := maxInt(0, total-viewportH)
	scroll := clampInt(a.scrollEvt, 0, maxScroll)
	a.scrollEvt = scroll
	f.scrollVal, f.maxScroll = scroll, maxScroll

	y := listTop - scroll
	for _, e := range f.events {
		f.evtRows = append(f.evtRows, evtRowLayout{ev: e, card: window.Rect{X: cardX, Y: y, W: cardW, H: evtRowH}})
		y += evtRowH + rowGap
	}
}

func (a *App) layoutSettings(f *frame) {
	viewportH := settingsBot - settingsTop
	rowsH := 0
	if len(f.ignored) > 0 {
		rowsH = len(f.ignored)*(40+rowGap) - rowGap
	} else {
		rowsH = 26
	}
	// 36 标题栏(返回+设置) + 24 描述行 + 忽略列表 + 12 间距 + 22 标题 + 4*19 说明 + 12 + 22 标题 + 18 路径 + 18 版本 + 12 底部
	totalH := 36 + 24 + rowsH + 12 + 22 + 4*19 + 12 + 22 + 18 + 18 + 12
	maxScroll := maxInt(0, totalH-viewportH)
	scroll := clampInt(a.scrollSet, 0, maxScroll)
	a.scrollSet = scroll
	f.scrollVal, f.maxScroll = scroll, maxScroll

	f.settingsBack = window.Rect{X: 16, Y: 64, W: 26, H: 26}
	f.hits = append(f.hits, hitRegion{hitBack, "", f.settingsBack})

	y := settingsTop - scroll + 40
	f.settingsTitleY = y
	y += 24
	if len(f.ignored) == 0 {
		f.settingsEmptyY = y
		y += 26
	} else {
		for _, entry := range f.ignored {
			card := window.Rect{X: cardX, Y: y, W: cardW, H: 40}
			btn := window.Rect{X: cardX + cardW - 10 - 52, Y: y + 8, W: 52, H: 24}
			f.ignRows = append(f.ignRows, ignRowLayout{entry: entry, card: card, btn: btn})
			clip := window.Rect{X: 0, Y: settingsTop, W: panelW, H: viewportH}
			if r, ok := clipTo(btn, clip); ok {
				f.hits = append(f.hits, hitRegion{hitUnignore, entry, r})
			}
			y += 40 + rowGap
		}
		y -= rowGap
	}
	y += 12
	y += 22
	for i := 0; i < 4; i++ {
		f.settingsNotesY[i] = y
		y += 19
	}
	y += 12
	f.settingsDirY = y
	y += 22
	f.settingsPathY = y
	y += 18
	f.settingsVerY = y
}

// ---------- 文本匹配 ----------

func svcMatches(s model.Service, q string) bool {
	if strings.Contains(strconv.Itoa(int(s.Port)), q) {
		return true
	}
	if strings.Contains(strings.ToLower(s.Process), q) ||
		strings.Contains(strings.ToLower(s.Exe), q) ||
		strings.Contains(strings.ToLower(s.Cmdline), q) ||
		strings.Contains(strconv.FormatUint(uint64(s.PID), 10), q) {
		return true
	}
	for _, a := range s.Addrs {
		if strings.Contains(strings.ToLower(a), q) {
			return true
		}
	}
	return false
}

func evtMatches(e model.Event, q string) bool {
	return strings.Contains(strconv.Itoa(int(e.Port)), q) ||
		strings.Contains(strconv.FormatUint(uint64(e.PID), 10), q) ||
		strings.Contains(strings.ToLower(e.Process), q) ||
		strings.Contains(strings.ToLower(e.Exe), q) ||
		strings.Contains(strings.ToLower(e.Addr), q)
}

// ---------- 展示辅助 ----------

func eventKindText(kind string) string {
	if kind == "up" {
		return "上线"
	}
	return "下线"
}

func formatBytes(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%d MB", b>>20)
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b>>10)
	case b == 0:
		return "—"
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	switch {
	case sec < 60:
		return fmt.Sprintf("%ds", sec)
	case sec < 3600:
		return fmt.Sprintf("%dm", sec/60)
	case sec < 86400:
		return fmt.Sprintf("%dh%02dm", sec/3600, (sec%3600)/60)
	default:
		return fmt.Sprintf("%dd%dh", sec/86400, (sec%86400)/3600)
	}
}

func formatClock(unix int64) string {
	return time.Unix(unix, 0).Format("15:04")
}

func hostPorts(addrs []string, port uint16) string {
	ps := make([]string, 0, len(addrs))
	for _, a := range addrs {
		ps = append(ps, net.JoinHostPort(a, strconv.Itoa(int(port))))
	}
	return strings.Join(ps, "  ")
}

func procSubline(s model.Service, now time.Time) string {
	sub := fmt.Sprintf("PID %d", s.PID)
	if s.StartUnix > 0 {
		sub += " · " + formatDuration(now.Unix()-s.StartUnix)
	}
	return sub
}
