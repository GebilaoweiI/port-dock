// Package filter 判定哪些监听进程属于 Windows 系统进程，以及是否命中用户忽略名单。
package filter

import (
	"path/filepath"
	"strings"

	"portdock/internal/model"
)

const defaultSystemRoot = `C:\Windows`

// kernelNames 是拿不到 exe 路径时的系统内核/系统服务进程名兜底（小写，不含 .exe）。
var kernelNames = map[string]bool{
	"system": true, "system idle process": true, "idle": true, "registry": true,
	"memcompression": true, "secure system": true, "system interrupts": true,
	"smss": true, "csrss": true, "wininit": true, "services": true, "lsass": true,
	"winlogon": true, "svchost": true, "fontdrvhost": true, "dwm": true,
}

// IsSystem 判断进程是否属于 Windows 系统进程：
//  1. PID 0 / 4；
//  2. exe 路径位于 %SystemRoot% 目录之下；
//  3. 进程账户是 NT AUTHORITY\*（SYSTEM / LOCAL SERVICE / NETWORK SERVICE 等）；
//  4. 内核进程名兜底。
func IsSystem(p model.ProcInfo, systemRoot string) bool {
	if p.PID == 0 || p.PID == 4 {
		return true
	}
	root := normalizeRoot(systemRoot)
	if p.Exe != "" {
		exe := strings.ToLower(strings.TrimSpace(strings.Trim(p.Exe, `"`)))
		if exe == root || strings.HasPrefix(exe, root+`\`) {
			return true
		}
	}
	if u := strings.ToUpper(strings.TrimSpace(p.Username)); strings.HasPrefix(u, `NT AUTHORITY\`) {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(p.Name))
	name = strings.TrimSuffix(name, ".exe")
	if name != "" && kernelNames[name] {
		return true
	}
	return false
}

func normalizeRoot(systemRoot string) string {
	r := strings.ToLower(strings.TrimSpace(systemRoot))
	if r == "" {
		r = strings.ToLower(defaultSystemRoot)
	}
	r = strings.TrimRight(r, `\`)
	return r
}

// MatchIgnore 判断忽略项是否命中进程：支持进程名（带/不带 .exe）或 exe 完整路径，大小写不敏感。
func MatchIgnore(entry string, p model.ProcInfo) bool {
	e := strings.ToLower(strings.TrimSpace(strings.Trim(entry, `"`)))
	if e == "" {
		return false
	}
	eNoExt := strings.TrimSuffix(e, ".exe")

	name := strings.ToLower(strings.TrimSpace(p.Name))
	nameNoExt := strings.TrimSuffix(name, ".exe")
	if name != "" && (e == name || eNoExt == nameNoExt) {
		return true
	}
	exe := strings.ToLower(strings.TrimSpace(strings.Trim(p.Exe, `"`)))
	if exe != "" {
		if e == exe || eNoExt == strings.TrimSuffix(exe, ".exe") {
			return true
		}
		if base := strings.ToLower(filepath.Base(exe)); e == base || eNoExt == strings.TrimSuffix(base, ".exe") {
			return true
		}
	}
	return false
}

// IsIgnored 判断进程是否命中忽略名单中任意一项。
func IsIgnored(ignored []string, p model.ProcInfo) bool {
	for _, e := range ignored {
		if MatchIgnore(e, p) {
			return true
		}
	}
	return false
}
