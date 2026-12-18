//go:build windows

package discovery

import (
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"portdock/internal/model"
)

// 原生兜底：gopsutil 对 SYSTEM / 服务账户进程常因权限打不开句柄，
// 这里用 PROCESS_QUERY_LIMITED_INFORMATION 读取 exe 路径、启动时间、内存与账户。

var (
	kernel32DLL = windows.NewLazySystemDLL("kernel32.dll")
	advapi32DLL = windows.NewLazySystemDLL("advapi32.dll")

	procOpenProcess               = kernel32DLL.NewProc("OpenProcess")
	procQueryFullProcessImageName = kernel32DLL.NewProc("QueryFullProcessImageNameW")
	procGetProcessTimes           = kernel32DLL.NewProc("GetProcessTimes")
	procGetProcessMemoryInfo      = kernel32DLL.NewProc("K32GetProcessMemoryInfo")

	procOpenProcessToken    = advapi32DLL.NewProc("OpenProcessToken")
	procGetTokenInformation = advapi32DLL.NewProc("GetTokenInformation")
	procLookupAccountSidW   = advapi32DLL.NewProc("LookupAccountSidW")
)

const (
	processQueryLimitedInfo = 0x1000
	processVMRead           = 0x0010
	processQueryInfo        = 0x0400
	tokenQuery              = 0x0008
	tokenUserInfo           = 1
)

type fileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

func fileTimeUnix(ft fileTime) int64 {
	v := int64(ft.HighDateTime)<<32 | int64(ft.LowDateTime)
	if v == 0 {
		return 0
	}
	return v/10_000_000 - 11_644_736_000
}

var (
	ntdllDLL           = windows.NewLazySystemDLL("ntdll.dll")
	procNtQuerySysInfo = ntdllDLL.NewProc("NtQuerySystemInformation")
)

// queryAllProcessNames 用 NtQuerySystemInformation(SystemProcessInformation)
// 取全部进程的映像名：不需要打开进程句柄，SYSTEM/服务账户进程也能拿到名字。
func queryAllProcessNames() map[uint32]string {
	const systemProcessInformation = 5
	const statusInfoLengthMismatch = 0xC0000004
	out := map[uint32]string{}
	size := uint32(1 << 20)
	for attempt := 0; attempt < 8; attempt++ {
		buf := make([]byte, size)
		var ret uint32
		status, _, _ := procNtQuerySysInfo.Call(systemProcessInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(&ret)))
		if status == statusInfoLengthMismatch || ret > size {
			if ret > size {
				size = ret + 65536
			} else {
				size *= 2
			}
			continue
		}
		if int32(status) < 0 {
			return out
		}
		off := 0
		for off+0x58 <= len(buf) {
			next := *(*uint32)(unsafe.Pointer(&buf[off]))
			pid := *(*uint32)(unsafe.Pointer(&buf[off+0x50]))
			var name string
			bufPtr := *(*uintptr)(unsafe.Pointer(&buf[off+0x40]))
			nameLen := int(*(*uint16)(unsafe.Pointer(&buf[off+0x38])))
			base := uintptr(unsafe.Pointer(&buf[0]))
			if bufPtr >= base && nameLen > 0 {
				nameOff := int(bufPtr - base)
				if nameOff+nameLen <= len(buf) && nameLen%2 == 0 {
					name = windows.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&buf[nameOff])), nameLen/2))
				}
			}
			if name != "" {
				out[pid] = name
			}
			if next == 0 {
				break
			}
			off += int(next)
		}
		return out
	}
	return out
}

// queryNativeProc 返回 pid 的原生进程信息；拿不到任何字段时 ok=false。
func queryNativeProc(pid uint32) (model.ProcInfo, bool) {
	info := model.ProcInfo{PID: pid}
	if pid == 0 || pid == 4 {
		return info, false
	}
	h, _, _ := procOpenProcess.Call(processQueryLimitedInfo|processVMRead, 0, uintptr(pid))
	if h == 0 {
		h, _, _ = procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	}
	if h == 0 {
		return info, false
	}
	defer procCloseHandleLocal(h)

	var buf [1024]uint16
	size := uint32(len(buf))
	if r, _, _ := procQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r != 0 && size > 0 {
		info.Exe = syscall.UTF16ToString(buf[:size])
		info.Name = filepath.Base(info.Exe)
	}

	var ct, et, kt, ut fileTime
	if r, _, _ := procGetProcessTimes.Call(h,
		uintptr(unsafe.Pointer(&ct)), uintptr(unsafe.Pointer(&et)),
		uintptr(unsafe.Pointer(&kt)), uintptr(unsafe.Pointer(&ut))); r != 0 {
		info.CreateTime = fileTimeUnix(ct)
	}

	var pmc processMemoryCounters
	pmc.Cb = uint32(unsafe.Sizeof(pmc))
	if r, _, _ := procGetProcessMemoryInfo.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.Cb)); r != 0 && pmc.WorkingSetSize > 0 {
		info.MemBytes = uint64(pmc.WorkingSetSize)
	}

	if u, ok := queryUsername(h); ok {
		info.Username = u
	}
	return info, info.Name != "" || info.Exe != ""
}

func queryUsername(h uintptr) (string, bool) {
	var tok uintptr
	if r, _, _ := procOpenProcessToken.Call(h, tokenQuery, uintptr(unsafe.Pointer(&tok))); r == 0 || tok == 0 {
		return "", false
	}
	defer procCloseHandleLocal(tok)

	var n uint32
	procGetTokenInformation.Call(tok, tokenUserInfo, 0, 0, uintptr(unsafe.Pointer(&n)))
	if n == 0 {
		return "", false
	}
	buf := make([]byte, n)
	if r, _, _ := procGetTokenInformation.Call(tok, tokenUserInfo, uintptr(unsafe.Pointer(&buf[0])), uintptr(n), uintptr(unsafe.Pointer(&n))); r == 0 || len(buf) < 8 {
		return "", false
	}
	// TOKEN_USER 首字段为 SID_AND_ATTRIBUTES{Sid *SID; Attributes DWORD}
	sidPtr := *(*uintptr)(unsafe.Pointer(&buf[0]))
	if sidPtr == 0 {
		return "", false
	}
	nameBuf := make([]uint16, 256)
	domBuf := make([]uint16, 256)
	nameLen := uint32(len(nameBuf))
	domLen := uint32(len(domBuf))
	var sidType uint32
	r, _, _ := procLookupAccountSidW.Call(0,
		sidPtr,
		uintptr(unsafe.Pointer(&nameBuf[0])), uintptr(unsafe.Pointer(&nameLen)),
		uintptr(unsafe.Pointer(&domBuf[0])), uintptr(unsafe.Pointer(&domLen)),
		uintptr(unsafe.Pointer(&sidType)))
	if r == 0 || nameLen == 0 {
		return "", false
	}
	name := syscall.UTF16ToString(nameBuf[:nameLen])
	if domLen > 0 {
		dom := syscall.UTF16ToString(domBuf[:domLen])
		if dom != "" {
			return dom + `\` + name, true
		}
	}
	return name, true
}

var procCloseHandleLocal = func() func(uintptr) {
	closeHandle := kernel32DLL.NewProc("CloseHandle")
	return func(h uintptr) { closeHandle.Call(h) }
}()
