//go:build windows

package discovery

import (
	"net"
	"os"
	"testing"
)

// 集成测试：真实监听一个本地端口，采集器应能看到它并拿到自己的进程名。
func TestCollectorFindsOwnListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("cannot listen: %v", err)
	}
	defer ln.Close()
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	self := uint32(os.Getpid())

	ls, procs, err := NewCollector().Collect()
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	found := false
	for _, l := range ls {
		if l.Port == port && l.PID == self {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("own listener %d (pid %d) not found among %d listeners", port, self, len(ls))
	}
	info, ok := procs[self]
	if !ok || info.Name == "" {
		t.Fatalf("own proc info missing name: %+v ok=%v", info, ok)
	}
}

func TestParsePortsRoundTripSanity(t *testing.T) {
	// 确保 swapPort 与实际端口号约定一致（8080=0x1F90）
	if got := swapPort(0x901F); got != 8080 {
		t.Fatalf("swapPort(0x901F)=%d want 8080", got)
	}
}
