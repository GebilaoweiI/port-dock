package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"portdock/internal/window"
)

// 配色：深色玻璃质感，薄荷绿强调色。
var (
	colBgTop      = argb(19, 24, 33)
	colBgBottom   = argb(10, 13, 18)
	colCard       = argb(21, 27, 36)
	colCardHover  = argb(28, 36, 48)
	colBorder     = argb(35, 44, 57)
	colDivider    = argb(30, 38, 51)
	colText       = argb(232, 238, 245)
	colTextSub    = argb(147, 162, 182)
	colTextMuted  = argb(94, 109, 130)
	colAccent     = argb(61, 220, 151)
	colAccentText = argb(86, 230, 172)
	colAccentBg   = argb(23, 56, 46)
	colDanger     = argb(248, 113, 113)
	colDangerBg   = argb(58, 27, 31)
	colUpBg       = argb(19, 58, 44)
	colSearchBg   = argb(17, 22, 30)
	colBtn        = argb(30, 38, 50)
	colBtnHover   = argb(42, 52, 68)
	colIconBtnHov = argb(26, 33, 44)
	colScroll     = argb(51, 65, 85)
)

var notesLines = [4]string{
	"· 在服务详情点「忽略此进程」可隐藏微信、Steam 等噪声",
	"· 忽略名单与窗口位置保存在 exe 同目录的 settings.json",
	"· 端口每 2 秒自动刷新，上下线记录写入 history.jsonl",
	"· 仅读取本机监听端口，不联网、不上传任何数据",
}

func (a *App) paint(hdc uintptr) {
	f := a.buildFrame()
	w, h := f.cw, f.ch
	if w <= 0 || h <= 0 {
		return
	}
	if !backbuf.ensure(hdc, w, h) {
		return
	}
	g := newGraphics(backbuf.dc)
	if g != 0 {
		drawShapes(g, f)
		deleteGraphics(g)
	}
	procGdiFlush.Call()
	drawTexts(backbuf.dc, f)
	procBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), backbuf.dc, 0, 0, srcCopy)
}

// ---------- 形状层（GDI+） ----------

func drawShapes(g uintptr, f *frame) {
	if f.mode == 1 {
		drawRailShapes(g, f)
		return
	}
	fillGradientRectV(g, 0, 0, f.cw, f.ch, colBgTop, colBgBottom)
	// 顶部细高光
	fillRect(g, 22, 0, 296, 1, withAlpha(colAccent, 110))

	// logo：薄荷色圆角方块 + 三根深色信号条
	fillRoundRect(g, 16, 15, 24, 24, 7, colAccent)
	fillRoundRect(g, 20, 24, 4, 9, 2, argb(11, 46, 34))
	fillRoundRect(g, 26, 20, 4, 13, 2, argb(11, 46, 34))
	fillRoundRect(g, 32, 26, 4, 7, 2, argb(11, 46, 34))

	// header 按钮背景
	drawIconBtnBg(g, f.pinRect, f.hover.kind == hitPin, f.pinned, true)
	drawIconBtnBg(g, f.gearRect, f.hover.kind == hitGear, f.view == 2, false)
	drawIconBtnBg(g, f.closeRect, f.hover.kind == hitClose, false, false)

	if f.view == 2 {
		drawSettingsShapes(g, f)
		return
	}

	// 状态点
	fillCircle(g, 21, 74, 7, withAlpha(colAccent, 26))
	fillCircle(g, 21, 74, 3, colAccent)
	if f.hover.kind == hitRefresh {
		fillRoundRect(g, f.refreshRect.X, f.refreshRect.Y, f.refreshRect.W, f.refreshRect.H, 8, colIconBtnHov)
	}

	// 搜索框
	border := colBorder
	if f.searchActive || f.hover.kind == hitSearch {
		border = argb(38, 92, 72)
	}
	fillRoundRectBorder(g, 16, 92, 308, 32, 9, border, colSearchBg)
	if f.searchActive {
		cx := 46 + measureText(backbuf.dc, f.searchText, uiFamily, 12, 400)
		if cx > 284 {
			cx = 284
		}
		fillRect(g, cx+1, 101, 1, 14, colAccent)
	}
	if f.searchText != "" && f.hover.kind == hitSearchClear {
		fillRoundRect(g, f.searchClearRect.X, f.searchClearRect.Y, f.searchClearRect.W, f.searchClearRect.H, 11, colIconBtnHov)
	}

	// 页签
	if f.view == 0 {
		fillRoundRect(g, f.tabSvcRect.X, f.tabSvcRect.Y, f.tabSvcRect.W, f.tabSvcRect.H, 8, colAccentBg)
	} else if f.hover.kind == hitTabServices {
		fillRoundRect(g, f.tabSvcRect.X, f.tabSvcRect.Y, f.tabSvcRect.W, f.tabSvcRect.H, 8, colIconBtnHov)
	}
	if f.view == 1 {
		fillRoundRect(g, f.tabEvtRect.X, f.tabEvtRect.Y, f.tabEvtRect.W, f.tabEvtRect.H, 8, colAccentBg)
	} else if f.hover.kind == hitTabEvents {
		fillRoundRect(g, f.tabEvtRect.X, f.tabEvtRect.Y, f.tabEvtRect.W, f.tabEvtRect.H, 8, colIconBtnHov)
	}

	// 列表区域
	clipRect(g, f.listClip.X, f.listClip.Y, f.listClip.W, f.listClip.H)
	if f.view == 0 {
		if len(f.services) == 0 {
			drawEmptyIcon(g, 170, 258)
		}
		for _, row := range f.svcRows {
			if row.card.Bottom() <= listTop || row.card.Y >= listBottom {
				continue
			}
			bg := colCard
			if (f.hover.kind == hitRow || f.hover.kind == hitIgnore) && f.hover.key == row.svc.Key {
				bg = colCardHover
			}
			fillRoundRect(g, row.card.X, row.card.Y, row.card.W, row.card.H, 10, bg)
			cy := row.card.Y + svcRowH/2
			fillCircle(g, row.card.X+16, cy, 8, withAlpha(colAccent, 24))
			fillCircle(g, row.card.X+16, cy, 4, colAccent)
			if row.expanded {
				fillRect(g, row.card.X+12, row.detailTop, row.card.W-24, 1, colDivider)
				btnBg := colBtn
				if f.hover.kind == hitIgnore && f.hover.key == row.svc.Key {
					btnBg = colBtnHover
				}
				fillRoundRect(g, row.ignoreBtn.X, row.ignoreBtn.Y, row.ignoreBtn.W, row.ignoreBtn.H, 11, btnBg)
			}
		}
	} else {
		if len(f.events) == 0 {
			drawEmptyIcon(g, 170, 258)
		}
		for _, row := range f.evtRows {
			if row.card.Bottom() <= listTop || row.card.Y >= listBottom {
				continue
			}
			fillRoundRect(g, row.card.X, row.card.Y, row.card.W, row.card.H, 10, colCard)
			bg := colDangerBg
			if row.ev.Kind == "up" {
				bg = colUpBg
			}
			fillRoundRect(g, row.card.X+12, row.card.Y+12, 24, 24, 8, bg)
		}
	}
	resetClip(g)

	// 滚动条
	if f.maxScroll > 0 && f.cw >= panelW {
		drawScrollbar(g, listTop, listBottom-listTop, f)
	}
}

func drawIconBtnBg(g uintptr, r window.Rect, hover, active, accentActive bool) {
	switch {
	case active && accentActive:
		fillRoundRect(g, r.X, r.Y, r.W, r.H, 8, colAccentBg)
	case active:
		fillRoundRect(g, r.X, r.Y, r.W, r.H, 8, colIconBtnHov)
	case hover:
		fillRoundRect(g, r.X, r.Y, r.W, r.H, 8, colIconBtnHov)
	}
}

func drawEmptyIcon(g uintptr, cx, cy int) {
	fillCircle(g, cx, cy, 24, colCard)
	fillCircle(g, cx, cy, 23, argb(17, 22, 30))
	fillCircle(g, cx, cy, 24, withAlpha(colBorder, 180))
	fillCircle(g, cx, cy, 22, argb(17, 22, 30))
}

func drawScrollbar(g uintptr, top, vp int, f *frame) {
	thumbH := vp * vp / (vp + f.maxScroll)
	if thumbH < 28 {
		thumbH = 28
	}
	if thumbH > vp {
		thumbH = vp
	}
	usable := vp - thumbH
	thumbY := top
	if usable > 0 && f.maxScroll > 0 {
		thumbY = top + f.scrollVal*usable/f.maxScroll
	}
	fillRoundRect(g, 332, thumbY, 3, thumbH, 1, colScroll)
}

func drawSettingsShapes(g uintptr, f *frame) {
	// 返回按钮
	if f.hover.kind == hitBack {
		fillRoundRect(g, f.settingsBack.X, f.settingsBack.Y, f.settingsBack.W, f.settingsBack.H, 8, colIconBtnHov)
	}
	clipRect(g, 0, settingsTop, panelW, settingsBot-settingsTop)
	for _, row := range f.ignRows {
		fillRoundRect(g, row.card.X, row.card.Y, row.card.W, row.card.H, 10, colCard)
		bg := colBtn
		if f.hover.kind == hitUnignore && f.hover.key == row.entry {
			bg = colBtnHover
		}
		fillRoundRect(g, row.btn.X, row.btn.Y, row.btn.W, row.btn.H, 12, bg)
	}
	resetClip(g)
	if f.maxScroll > 0 && f.cw >= panelW {
		drawScrollbar(g, settingsTop, settingsBot-settingsTop, f)
	}
}

func drawRailShapes(g uintptr, f *frame) {
	fillRect(g, 0, 0, f.cw, f.ch, argb(12, 16, 22))
	if f.railSide == window.Top || f.railSide == window.Bottom {
		const pw, ph = 36, 4
		x, y := (f.cw-pw)/2, (f.ch-ph)/2
		fillRoundRect(g, x-2, y-2, pw+4, ph+4, 4, withAlpha(colAccent, 48))
		fillRoundRect(g, x, y, pw, ph, 2, colAccent)
	} else {
		const pw, ph = 4, 36
		x, y := (f.cw-pw)/2, (f.ch-ph)/2
		fillRoundRect(g, x-2, y-2, pw+4, ph+4, 4, withAlpha(colAccent, 48))
		fillRoundRect(g, x, y, pw, ph, 2, colAccent)
	}
}

// ---------- 文字层（GDI DrawTextW） ----------

func drawTexts(hdc uintptr, f *frame) {
	if f.mode == 1 {
		return
	}
	txt := func(text, family string, px, weight int, color uint32, x, y, w, h, align int, vcenter, ellipsis bool) {
		gdiText(hdc, text, family, px, weight, color, x, y, w, h, align, vcenter, ellipsis)
	}

	// header
	txt("Port Dock", uiFamily, 15, 700, colText, 48, 11, 160, 20, 0, true, false)
	txt("本机应用服务监测", uiFamily, 10, 400, colTextMuted, 48, 31, 170, 14, 0, true, false)

	// header 图标
	icon := func(r window.Rect, glyph string, size int, color uint32) {
		txt(glyph, iconFamily, size, 400, color, r.X, r.Y, r.W, r.H, 1, true, false)
	}
	pinColor := colTextSub
	if f.pinned {
		pinColor = colAccentText
	} else if f.hover.kind == hitPin {
		pinColor = colText
	}
	icon(f.pinRect, "\uE718", 13, pinColor)
	gearColor := colTextSub
	if f.view == 2 {
		gearColor = colAccentText
	} else if f.hover.kind == hitGear {
		gearColor = colText
	}
	icon(f.gearRect, "\uE713", 13, gearColor)
	closeColor := colTextSub
	if f.hover.kind == hitClose {
		closeColor = colDanger
	}
	icon(f.closeRect, "\uE711", 11, closeColor)

	if f.view == 2 {
		drawSettingsTexts(hdc, f, txt, icon)
		return
	}

	// 状态条
	upd := "--:--:--"
	if !f.updated.IsZero() {
		upd = f.updated.Format("15:04:05")
	}
	status := fmt.Sprintf("%d 个应用服务在线 · %s 更新", f.totalSvcs, upd)
	txt(status, uiFamily, 11, 400, colTextSub, 32, 62, 262, 24, 0, true, false)
	refColor := colTextMuted
	if f.hover.kind == hitRefresh {
		refColor = colText
	}
	icon(f.refreshRect, "\uE72C", 11, refColor)

	// 搜索框
	searchIconColor := colTextMuted
	if f.searchActive {
		searchIconColor = colAccentText
	}
	icon(window.Rect{X: 24, Y: 96, W: 20, H: 24}, "\uE721", 11, searchIconColor)
	if f.searchText == "" {
		ph := "搜索端口、进程或 PID"
		if f.searchActive {
			ph = "输入端口 / 进程 / PID…"
		}
		txt(ph, uiFamily, 11, 400, colTextMuted, 46, 92, 236, 32, 0, true, false)
	} else {
		txt(f.searchText, uiFamily, 12, 400, colText, 46, 92, 240, 32, 0, true, true)
	}
	if f.searchText != "" {
		clr := colTextMuted
		if f.hover.kind == hitSearchClear {
			clr = colText
		}
		icon(f.searchClearRect, "\uE711", 9, clr)
	}

	// 页签
	svcColor, evtColor := colTextMuted, colTextMuted
	if f.view == 0 {
		svcColor = colAccentText
	} else if f.hover.kind == hitTabServices {
		svcColor = colTextSub
	}
	if f.view == 1 {
		evtColor = colAccentText
	} else if f.hover.kind == hitTabEvents {
		evtColor = colTextSub
	}
	svcW := 600
	if f.view == 0 {
		svcW = 700
	}
	evtW := 600
	if f.view == 1 {
		evtW = 700
	}
	txt(fmt.Sprintf("服务 %d", len(f.services)), uiFamily, 11, svcW, svcColor, f.tabSvcRect.X, f.tabSvcRect.Y, f.tabSvcRect.W, f.tabSvcRect.H, 1, true, false)
	txt(fmt.Sprintf("事件 %d", len(f.events)), uiFamily, 11, evtW, evtColor, f.tabEvtRect.X, f.tabEvtRect.Y, f.tabEvtRect.W, f.tabEvtRect.H, 1, true, false)

	// 列表文字（裁剪到列表区域）
	clipHdc(hdc, 0, listTop, panelW, listBottom-listTop)
	if f.view == 0 {
		if len(f.services) == 0 {
			icon(window.Rect{X: 148, Y: 236, W: 44, H: 44}, "\uE721", 16, colTextMuted)
			txt("未发现应用服务", uiFamily, 13, 600, colTextSub, 40, 296, 260, 22, 1, true, false)
			sub := "启动本地服务后会自动出现在这里"
			if f.hasQuery {
				sub = "没有匹配的搜索结果"
			}
			txt(sub, uiFamily, 10, 400, colTextMuted, 40, 322, 260, 20, 1, true, false)
		}
		now := time.Now()
		for _, row := range f.svcRows {
			if row.card.Bottom() <= listTop || row.card.Y >= listBottom {
				continue
			}
			s := row.svc
			cy := row.card.Y + svcRowH/2
			txt(strconv.Itoa(int(s.Port)), monoFamily, 16, 700, colText, 40, cy-14, 60, 28, 0, true, true)
			txt(s.Process, uiFamily, 12, 600, colText, 104, row.card.Y+8, 150, 20, 0, true, true)
			txt(procSubline(s, now), uiFamily, 10, 400, colTextMuted, 104, row.card.Y+28, 160, 16, 0, true, true)
			txt(formatBytes(s.MemBytes), uiFamily, 10, 400, colTextSub, 250, cy-10, 66, 20, 2, true, false)
			if row.expanded {
				dt := row.detailTop
				label := func(y int, l, v string) {
					txt(l, uiFamily, 10, 400, colTextMuted, 42, y, 28, 17, 0, true, false)
					txt(v, uiFamily, 10, 400, colTextSub, 72, y, 246, 17, 0, true, true)
				}
				exe := s.Exe
				if exe == "" {
					exe = "未知"
				}
				cmd := s.Cmdline
				if cmd == "" {
					cmd = "—"
				}
				label(dt+7, "路径", exe)
				label(dt+24, "命令", cmd)
				listen := hostPorts(s.Addrs, s.Port)
				if s.Username != "" {
					if listen != "" {
						listen += " · " + s.Username
					} else {
						listen = s.Username
					}
				}
				label(dt+41, "监听", listen)
				startText := "启动时间未知"
				if s.StartUnix > 0 {
					startText = "启动 " + formatClock(s.StartUnix)
				}
				txt(startText, uiFamily, 10, 400, colTextMuted, 42, dt+68, 180, 22, 0, true, true)
				btnColor := colTextSub
				if f.hover.kind == hitIgnore && f.hover.key == s.Key {
					btnColor = colText
				}
				txt("忽略此进程", uiFamily, 10, 400, btnColor, row.ignoreBtn.X, row.ignoreBtn.Y, row.ignoreBtn.W, row.ignoreBtn.H, 1, true, false)
			}
		}
	} else {
		if len(f.events) == 0 {
			icon(window.Rect{X: 148, Y: 236, W: 44, H: 44}, "\uE81C", 16, colTextMuted)
			txt("暂无上下线事件", uiFamily, 13, 600, colTextSub, 40, 296, 260, 22, 1, true, false)
			txt("服务上线或下线时会自动记录在这里", uiFamily, 10, 400, colTextMuted, 40, 322, 260, 20, 1, true, false)
		}
		for _, row := range f.evtRows {
			if row.card.Bottom() <= listTop || row.card.Y >= listBottom {
				continue
			}
			e := row.ev
			glyph, color := "\uE74A", colAccent
			if e.Kind != "up" {
				glyph, color = "\uE74B", colDanger
			}
			icon(window.Rect{X: row.card.X + 12, Y: row.card.Y + 12, W: 24, H: 24}, glyph, 11, color)
			line1 := fmt.Sprintf("%d %s · %s", e.Port, eventKindText(e.Kind), e.Process)
			txt(line1, uiFamily, 11, 600, colText, row.card.X+48, row.card.Y+6, 256, 20, 0, true, true)
			parts := []string{e.Time.Format("15:04:05"), fmt.Sprintf("PID %d", e.PID)}
			if e.Addr != "" {
				parts = append(parts, e.Addr)
			}
			txt(strings.Join(parts, " · "), uiFamily, 10, 400, colTextMuted, row.card.X+48, row.card.Y+25, 256, 16, 0, true, true)
		}
	}
	restoreHdc(hdc)
}

func drawSettingsTexts(hdc uintptr, f *frame, txt func(text, family string, px, weight int, color uint32, x, y, w, h, align int, vcenter, ellipsis bool), icon func(r window.Rect, glyph string, size int, color uint32)) {
	backColor := colTextSub
	if f.hover.kind == hitBack {
		backColor = colText
	}
	icon(f.settingsBack, "\uE72B", 11, backColor)
	txt("设置", uiFamily, 14, 700, colText, 50, 64, 140, 26, 0, true, false)

	clipHdc(hdc, 0, settingsTop, panelW, settingsBot-settingsTop)
	txt(fmt.Sprintf("已忽略的进程 · %d", len(f.ignored)), uiFamily, 10, 400, colTextMuted, 16, f.settingsTitleY, 300, 22, 0, true, false)
	if len(f.ignored) == 0 {
		txt("暂无忽略项，可在服务详情里点「忽略此进程」", uiFamily, 10, 400, colTextMuted, 16, f.settingsEmptyY, 308, 22, 0, true, true)
	}
	for _, row := range f.ignRows {
		txt(row.entry, uiFamily, 10, 400, colTextSub, 24, row.card.Y, 232, 40, 0, true, true)
		c := colTextSub
		if f.hover.kind == hitUnignore && f.hover.key == row.entry {
			c = colText
		}
		txt("恢复", uiFamily, 10, 400, c, row.btn.X, row.btn.Y, row.btn.W, row.btn.H, 1, true, false)
	}
	for i, line := range notesLines {
		txt(line, uiFamily, 10, 400, colTextMuted, 16, f.settingsNotesY[i], 308, 19, 0, true, true)
	}
	txt("数据目录", uiFamily, 10, 400, colTextMuted, 16, f.settingsDirY, 200, 22, 0, true, false)
	txt(f.dataDir, monoFamily, 10, 400, colTextSub, 16, f.settingsPathY, 308, 18, 0, true, true)
	txt("Port Dock "+f.version, uiFamily, 10, 400, colTextMuted, 16, f.settingsVerY, 308, 18, 0, true, false)
	restoreHdc(hdc)
}

func clipHdc(hdc uintptr, x, y, w, h int) {
	procSaveDC.Call(hdc)
	procIntersectClipRect.Call(hdc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h))
}

func restoreHdc(hdc uintptr) {
	procRestoreDC.Call(hdc, ^uintptr(0)) // -1: 最近一次保存的状态
}
