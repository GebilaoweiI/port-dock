package main

import (
	"log"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"portdock/internal/store"
)

// version 可在构建时通过 -ldflags "-X main.version=x.y.z" 覆盖。
var version = "0.1.1"

const (
	mutexName = `Local\PortDock.SingleInstance`
	windowCls = "PortDockWnd"
)

// notifyExistingInstance 已有实例时唤醒它展开并退出本次启动。
func notifyExistingInstance() {
	cls, err := windows.UTF16PtrFromString(windowCls)
	if err != nil {
		return
	}
	if hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0); hwnd != 0 {
		procPostMessageW.Call(hwnd, wmAppExpand, 0, 0)
	}
}

func messageLoop() {
	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func main() {
	// 关键：Win32 窗口属于创建它的线程，消息循环必须固定在同一 OS 线程上，
	// 否则 Go 调度器把主 goroutine 迁到别的线程后，窗口消息就再也泵不到了（表现为随机卡死）。
	runtime.LockOSThread()

	initOnce()

	// 单实例：已有实例时通知它展开并退出本次启动。
	name, _ := windows.UTF16PtrFromString(mutexName)
	mtx, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if mtx != 0 {
			_ = windows.CloseHandle(mtx)
		}
		notifyExistingInstance()
		return
	}
	if mtx != 0 {
		defer windows.CloseHandle(mtx)
	}

	dir := store.ResolveDataDir()
	if gerr := initGdiplus(); gerr != nil {
		log.Printf("gdiplus init: %v", gerr)
	}
	defer shutdownGdiplus()

	app := newApp(dir, version)
	if werr := app.initWindow(); werr != nil {
		// 无控制台窗口，写一份临时错误日志便于排查
		if f, ferr := os.CreateTemp("", "port-dock-err-*.log"); ferr == nil {
			_, _ = f.WriteString(werr.Error())
			_ = f.Close()
		}
		os.Exit(1)
	}
	showWindowNoActivate(app.hwnd)
	app.startLoops()
	messageLoop()
}
