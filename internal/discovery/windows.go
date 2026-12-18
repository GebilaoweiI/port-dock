//go:build windows

package discovery

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/sys/windows"

	"portdock/internal/model"
)

var (
	iphlpapiDLL             = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapiDLL.NewProc("GetExtendedTcpTable")
)

const (
	afInet                   = 2
	afInet6                  = 23
	tcpTableOwnerPidListener = 3
	errInsufficientBuffer    = 122
)

// Collector 通过 Win32 GetExtendedTcpTable 枚举 TCP 监听端口，再用 gopsutil 补进程信息。
// 静态字段按 (PID, 创建时间) 缓存，内存占用每次重新取。
type Collector struct {
	mu    sync.Mutex
	cache map[uint32]cachedProc
}

type cachedProc struct {
	createTime int64
	info       model.ProcInfo
}

// NewCollector 创建采集器。
func NewCollector() *Collector {
	return &Collector{cache: map[uint32]cachedProc{}}
}

// Collect 实现 monitor.Collector。
func (c *Collector) Collect() ([]model.Listener, map[uint32]model.ProcInfo, error) {
	v4, err := getTCPTable(afInet)
	if err != nil {
		return nil, nil, err
	}
	var listeners []model.Listener
	listeners = append(listeners, parseTCP4Table(v4)...)
	// IPv6 表拿不到不致命，保留 IPv4 结果。
	if v6, err := getTCPTable(afInet6); err == nil {
		listeners = append(listeners, parseTCP6Table(v6)...)
	}
	return listeners, c.procMap(listeners), nil
}

// procNamesCompat 供缓存失效后仍能从进程表拿名字。
func (c *Collector) procNames() map[uint32]string {
	return queryAllProcessNames()
}

func getTCPTable(af uint32) ([]byte, error) {
	var size uint32
	r, _, _ := procGetExtendedTcpTable.Call(
		0, uintptr(unsafe.Pointer(&size)), 0,
		uintptr(af), tcpTableOwnerPidListener, 0,
	)
	if r == 0 && size == 0 {
		return nil, nil
	}
	if r != errInsufficientBuffer && r != 0 {
		return nil, fmt.Errorf("GetExtendedTcpTable(af=%d): win32 code %d", af, r)
	}
	for attempt := 0; attempt < 3; attempt++ {
		if size == 0 {
			return nil, nil
		}
		buf := make([]byte, size)
		r, _, _ = procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0,
			uintptr(af), tcpTableOwnerPidListener, 0,
		)
		if r == 0 {
			return buf[:size], nil
		}
		if r != errInsufficientBuffer {
			return nil, fmt.Errorf("GetExtendedTcpTable(af=%d): win32 code %d", af, r)
		}
	}
	return nil, fmt.Errorf("GetExtendedTcpTable(af=%d): buffer size unstable", af)
}

func (c *Collector) procMap(listeners []model.Listener) map[uint32]model.ProcInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[uint32]model.ProcInfo)
	seen := make(map[uint32]bool, len(listeners))
	names := queryAllProcessNames()
	for _, l := range listeners {
		if seen[l.PID] {
			continue
		}
		seen[l.PID] = true
		info := c.procInfoLocked(l.PID)
		if info.Name == "" {
			info.Name = names[l.PID]
		}
		out[l.PID] = info
	}
	if len(c.cache) > 64 {
		for pid := range c.cache {
			if !seen[pid] {
				delete(c.cache, pid)
			}
		}
	}
	return out
}

func (c *Collector) procInfoLocked(pid uint32) model.ProcInfo {
	native, _ := queryNativeProc(pid)
	ctSec := native.CreateTime
	// 命中缓存时沿用静态字段（exe/命令/账户/启动时间），只刷新内存。
	if cached, ok := c.cache[pid]; ok && ctSec != 0 && cached.createTime == ctSec {
		info := cached.info
		if native.MemBytes > 0 {
			info.MemBytes = native.MemBytes
		}
		if info.Username == "" {
			info.Username = native.Username
		}
		if info.Exe == "" {
			info.Exe = native.Exe
			if info.Name == "" {
				info.Name = native.Name
			}
		}
		return info
	}

	info := native
	if p, err := process.NewProcess(int32(pid)); err == nil {
		if info.Name == "" {
			if n, err := p.Name(); err == nil {
				info.Name = n
			}
		}
		if info.Exe == "" {
			if e, err := p.Exe(); err == nil {
				info.Exe = strings.TrimSpace(e)
			}
		}
		if cl, err := p.Cmdline(); err == nil && cl != "" {
			info.Cmdline = strings.TrimSpace(cl)
		}
		if info.Username == "" {
			if u, err := p.Username(); err == nil {
				info.Username = strings.TrimSpace(u)
			}
		}
		if info.CreateTime == 0 {
			if ct, err := p.CreateTime(); err == nil {
				info.CreateTime = ct / 1000
			}
		}
		if info.MemBytes == 0 {
			if mi, err := p.MemoryInfo(); err == nil && mi != nil {
				info.MemBytes = mi.RSS
			}
		}
	}
	if info.Name == "" && info.Exe != "" {
		info.Name = filepath.Base(info.Exe)
	}
	if ctSec != 0 {
		c.cache[pid] = cachedProc{createTime: ctSec, info: info}
	}
	return info
}
