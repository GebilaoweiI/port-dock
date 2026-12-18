package filter

import (
	"testing"

	"portdock/internal/model"
)

func TestIsSystem(t *testing.T) {
	root := `C:\Windows`
	cases := []struct {
		name string
		p    model.ProcInfo
		want bool
	}{
		{"RDP 服务在 System32 下", model.ProcInfo{PID: 1234, Name: "svchost.exe", Exe: `C:\Windows\System32\svchost.exe`, Username: `NT AUTHORITY\SYSTEM`}, true},
		{"大小写不敏感", model.ProcInfo{PID: 1234, Name: "svchost.exe", Exe: `c:\windows\system32\svchost.exe`}, true},
		{"System 内核 PID 4", model.ProcInfo{PID: 4, Name: "System"}, true},
		{"Idle PID 0", model.ProcInfo{PID: 0, Name: "System Idle Process"}, true},
		{"SYSTEM 账户即使路径不在 Windows 下", model.ProcInfo{PID: 900, Name: "winrdp.exe", Exe: `C:\Program Files\Foo\foo.exe`, Username: `NT AUTHORITY\SYSTEM`}, true},
		{"LOCAL SERVICE 账户", model.ProcInfo{PID: 901, Name: "foo.exe", Exe: `C:\Program Files\Foo\foo.exe`, Username: `NT AUTHORITY\LOCAL SERVICE`}, true},
		{"Java 应用服务是应用", model.ProcInfo{PID: 5000, Name: "java.exe", Exe: `C:\Program Files\Eclipse Adoptium\jdk-17\bin\java.exe`, Username: `DESKTOP\EDY`}, false},
		{"Node 应用", model.ProcInfo{PID: 5001, Name: "node.exe", Exe: `C:\Program Files\nodejs\node.exe`, Username: `DESKTOP\EDY`}, false},
		{"exe 在 Windows 目录前缀但不是子路径不算", model.ProcInfo{PID: 5002, Name: "app.exe", Exe: `C:\WindowsApps\app.exe`}, false},
		{"空 exe 且无系统身份不误判为系统", model.ProcInfo{PID: 5003, Name: "java.exe"}, false},
		{"空 exe 的系统内核进程名兜底", model.ProcInfo{PID: 5004, Name: "Registry"}, true},
		{"根目录大小写与尾斜杠归一", model.ProcInfo{PID: 5005, Name: "x.exe", Exe: `C:\Windows\System32\x.exe`}, true},
	}
	for _, c := range cases {
		if got := IsSystem(c.p, root); got != c.want {
			t.Errorf("%s: IsSystem=%v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsSystemEmptyRootStillUsesAccountAndPid(t *testing.T) {
	if !IsSystem(model.ProcInfo{PID: 4}, "") {
		t.Fatal("PID 4 should be system regardless of systemRoot")
	}
	if !IsSystem(model.ProcInfo{PID: 77, Exe: `C:\Windows\a.exe`}, "") {
		t.Fatal("empty systemRoot should fall back to default C:\\Windows")
	}
}

func TestMatchIgnore(t *testing.T) {
	p := model.ProcInfo{PID: 1, Name: "java.exe", Exe: `C:\Program Files\Eclipse Adoptium\jdk-17\bin\java.exe`}
	yes := []string{"java", "java.exe", "JAVA", `c:\program files\eclipse adoptium\jdk-17\bin\java.exe`, "  java.EXE  "}
	for _, e := range yes {
		if !MatchIgnore(e, p) {
			t.Errorf("entry %q should match", e)
		}
	}
	no := []string{"", "node", "javaw", "java.exea", `C:\Program Files\Eclipse Adoptium\jdk-17\bin\java.exe.bak`}
	for _, e := range no {
		if MatchIgnore(e, p) {
			t.Errorf("entry %q should not match", e)
		}
	}
}

func TestIsIgnored(t *testing.T) {
	p := model.ProcInfo{Name: "WeChat.exe", Exe: `C:\Program Files\Tencent\WeChat\WeChat.exe`}
	if !IsIgnored([]string{"node", "wechat"}, p) {
		t.Fatal("wechat should be ignored")
	}
	if IsIgnored(nil, p) {
		t.Fatal("empty ignore list should not ignore")
	}
	if IsIgnored([]string{"", "  "}, p) {
		t.Fatal("blank entries should not match everything")
	}
}

func TestMatchIgnoreNoExe(t *testing.T) {
	p := model.ProcInfo{Name: "steam.exe"}
	if !MatchIgnore("steam", p) {
		t.Fatal("should match by name when exe is empty")
	}
	if MatchIgnore("steam.exe", model.ProcInfo{Name: "my-steam.exe"}) {
		t.Fatal("substring must not match")
	}
}
