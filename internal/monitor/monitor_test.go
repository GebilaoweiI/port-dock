package monitor

import (
	"errors"
	"testing"
	"time"

	"portdock/internal/model"
)

type fakeCollector struct {
	listeners []model.Listener
	procs     map[uint32]model.ProcInfo
	err       error
}

func (f *fakeCollector) Collect() ([]model.Listener, map[uint32]model.ProcInfo, error) {
	if f.err != nil {
		return nil, nil, f.err
	}
	return f.listeners, f.procs, nil
}

type fakeSink struct{ events []model.Event }

func (s *fakeSink) AppendEvent(e model.Event) error {
	s.events = append(s.events, e)
	return nil
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func javaProc() model.ProcInfo {
	return model.ProcInfo{PID: 100, Name: "java.exe", Exe: `C:\Program Files\Eclipse Adoptium\jdk-17\bin\java.exe`, Username: `DESKTOP\EDY`, CreateTime: 1765000000, MemBytes: 300 << 20}
}
func mysqlProc() model.ProcInfo {
	return model.ProcInfo{PID: 200, Name: "mysqld.exe", Exe: `C:\Program Files\MySQL\MySQL Server 8.0\bin\mysqld.exe`, Username: `NT SERVICE\MySQL80`, CreateTime: 1765000100, MemBytes: 150 << 20}
}
func svchostProc() model.ProcInfo {
	return model.ProcInfo{PID: 300, Name: "svchost.exe", Exe: `C:\Windows\System32\svchost.exe`, Username: `NT AUTHORITY\SYSTEM`}
}
func nodeProc() model.ProcInfo {
	return model.ProcInfo{PID: 400, Name: "node.exe", Exe: `C:\Program Files\nodejs\node.exe`, Username: `DESKTOP\EDY`, CreateTime: 1765000200}
}

func baseCollector() *fakeCollector {
	return &fakeCollector{
		listeners: []model.Listener{
			{Proto: "tcp", Addr: "0.0.0.0", Port: 8080, PID: 100},
			{Proto: "tcp", Addr: "127.0.0.1", Port: 3306, PID: 200},
			{Proto: "tcp", Addr: "0.0.0.0", Port: 135, PID: 300},
		},
		procs: map[uint32]model.ProcInfo{100: javaProc(), 200: mysqlProc(), 300: svchostProc()},
	}
}

func newTestMonitor(col *fakeCollector, clk *fakeClock, ignored ...string) (*Monitor, *fakeSink) {
	sink := &fakeSink{}
	m := New(Config{
		Collector: col, Sink: sink, Ignored: ignored,
		SystemRoot: `C:\Windows`, Now: clk.now, MaxEvents: 500,
	})
	return m, sink
}

func TestFirstStepSeedsWithoutEvents(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	got := m.Step()
	if len(got) != 2 {
		t.Fatalf("services=%d want 2 (system svchost excluded): %+v", len(got), got)
	}
	if got[0].Port != 3306 || got[1].Port != 8080 {
		t.Fatalf("sorted by port asc failed: %+v", got)
	}
	if len(m.Events()) != 0 || len(sink.events) != 0 {
		t.Fatalf("first step must not emit events: memory=%v sink=%v", m.Events(), sink.events)
	}
	if !m.LastUpdated().Equal(clk.t) {
		t.Fatalf("LastUpdated=%v want %v", m.LastUpdated(), clk.t)
	}
	if got[1].Process != "java.exe" || got[1].PID != 100 || len(got[1].Addrs) != 1 || got[1].Addrs[0] != "0.0.0.0" {
		t.Fatalf("java service fields wrong: %+v", got[1])
	}
}

func TestUpAndDownEvents(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	m.Step()

	// 新增 9090
	clk.t = clk.t.Add(2 * time.Second)
	col.listeners = append(col.listeners, model.Listener{Proto: "tcp", Addr: "127.0.0.1", Port: 9090, PID: 400})
	col.procs[400] = nodeProc()
	got := m.Step()
	if len(got) != 3 {
		t.Fatalf("services=%d want 3", len(got))
	}
	if len(sink.events) != 1 || sink.events[0].Kind != "up" || sink.events[0].Port != 9090 || sink.events[0].Process != "node.exe" || !sink.events[0].Time.Equal(clk.t) {
		t.Fatalf("up event wrong: %+v", sink.events)
	}

	// 8080 下线
	clk.t = clk.t.Add(3 * time.Second)
	col.listeners = col.listeners[:0]
	for _, l := range []model.Listener{
		{Proto: "tcp", Addr: "127.0.0.1", Port: 3306, PID: 200},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 135, PID: 300},
		{Proto: "tcp", Addr: "127.0.0.1", Port: 9090, PID: 400},
	} {
		col.listeners = append(col.listeners, l)
	}
	got = m.Step()
	if len(got) != 2 {
		t.Fatalf("services=%d want 2", len(got))
	}
	if len(sink.events) != 2 {
		t.Fatalf("events=%d want 2: %+v", len(sink.events), sink.events)
	}
	down := sink.events[1]
	if down.Kind != "down" || down.Port != 8080 || down.Process != "java.exe" || down.PID != 100 || !down.Time.Equal(clk.t) {
		t.Fatalf("down event wrong: %+v", down)
	}
	// 无变化再采一次不产生事件
	m.Step()
	if len(sink.events) != 2 {
		t.Fatalf("steady state must not emit events: %+v", sink.events)
	}
}

func TestIgnoreSuppressesSpuriousDown(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	m.Step() // java + mysql

	m.SetIgnored([]string{"java"})
	got := m.Step()
	if len(got) != 1 || got[0].Port != 3306 {
		t.Fatalf("ignored java should disappear from services: %+v", got)
	}
	if len(sink.events) != 0 {
		t.Fatalf("ignoring a running process must not emit down event: %+v", sink.events)
	}

	// 被忽略的进程新起端口也不产生 up
	col.listeners = append(col.listeners, model.Listener{Proto: "tcp", Addr: "127.0.0.1", Port: 8081, PID: 100})
	m.Step()
	if len(sink.events) != 0 {
		t.Fatalf("new listener of ignored process must not emit event: %+v", sink.events)
	}

	// 恢复忽略：8080 与 8081 一起重新出现，各记一条 up（按端口升序）
	m.SetIgnored(nil)
	got = m.Step()
	if len(got) != 3 {
		t.Fatalf("services after unignore=%d want 3", len(got))
	}
	if len(sink.events) != 2 || sink.events[0].Kind != "up" || sink.events[0].Port != 8080 || sink.events[1].Port != 8081 {
		t.Fatalf("expected up events for 8080 and 8081 on unignore: %+v", sink.events)
	}
}

func TestDualStackMerge(t *testing.T) {
	col := baseCollector()
	col.listeners = []model.Listener{
		{Proto: "tcp", Addr: "0.0.0.0", Port: 8080, PID: 100},
		{Proto: "tcp", Addr: "::", Port: 8080, PID: 100},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 8080, PID: 100}, // 重复行
	}
	col.procs = map[uint32]model.ProcInfo{100: javaProc()}
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	got := m.Step()
	if len(got) != 1 {
		t.Fatalf("dual-stack should merge to 1 row: %+v", got)
	}
	if len(got[0].Addrs) != 2 || got[0].Addrs[0] != "0.0.0.0" || got[0].Addrs[1] != "::" {
		t.Fatalf("addrs=%v want [0.0.0.0 ::]", got[0].Addrs)
	}
	// 下一次只保留一个地址（如 IPv4 关闭）不应产生事件
	col.listeners = col.listeners[:1]
	m.Step()
	if len(sink.events) != 0 {
		t.Fatalf("addr change alone must not emit events: %+v", sink.events)
	}
}

func TestPortReusedByNewPID(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	m.Step()

	newProc := javaProc()
	newProc.PID = 101
	col.listeners = []model.Listener{
		{Proto: "tcp", Addr: "127.0.0.1", Port: 3306, PID: 200},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 8080, PID: 101},
	}
	col.procs = map[uint32]model.ProcInfo{200: mysqlProc(), 101: newProc}
	got := m.Step()
	if len(got) != 2 || got[1].PID != 101 {
		t.Fatalf("service not updated: %+v", got)
	}
	if len(sink.events) != 2 {
		t.Fatalf("want down+up, got %+v", sink.events)
	}
	if sink.events[0].Kind != "down" || sink.events[0].PID != 100 || sink.events[1].Kind != "up" || sink.events[1].PID != 101 {
		t.Fatalf("events wrong: %+v", sink.events)
	}
	for _, e := range sink.events {
		if e.Port != 8080 {
			t.Fatalf("wrong port: %+v", e)
		}
	}
}

func TestUnknownProcessDegradesGracefully(t *testing.T) {
	col := &fakeCollector{
		listeners: []model.Listener{{Proto: "tcp", Addr: "127.0.0.1", Port: 5555, PID: 777}},
		procs:     map[uint32]model.ProcInfo{},
	}
	clk := &fakeClock{t: time.Now()}
	m, _ := newTestMonitor(col, clk)
	got := m.Step()
	if len(got) != 1 || got[0].Port != 5555 || got[0].Process != "未知进程" {
		t.Fatalf("missing proc should degrade: %+v", got)
	}
}

func TestCollectErrorKeepsLastState(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	m, sink := newTestMonitor(col, clk)
	m.Step()
	col.err = errors.New("boom")
	col.listeners = nil
	got := m.Step()
	if len(got) != 2 {
		t.Fatalf("error should keep last services: %+v", got)
	}
	if len(sink.events) != 0 {
		t.Fatalf("error should not emit events: %+v", sink.events)
	}
	if !m.LastUpdated().Equal(clk.t) {
		t.Fatal("LastUpdated should not change on error")
	}
}

func TestEventsCap(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	sink := &fakeSink{}
	m := New(Config{Collector: col, Sink: sink, SystemRoot: `C:\Windows`, Now: clk.now, MaxEvents: 3})
	m.Step()
	for i := 1; i <= 5; i++ {
		clk.t = clk.t.Add(time.Second)
		col.listeners = append(col.listeners, model.Listener{Proto: "tcp", Addr: "127.0.0.1", Port: uint16(9000 + i), PID: 400})
		m.Step()
	}
	ev := m.Events()
	if len(ev) != 3 {
		t.Fatalf("events cap: got %d want 3", len(ev))
	}
	if ev[0].Port != 9003 || ev[2].Port != 9005 {
		t.Fatalf("kept wrong slice: %+v", ev)
	}
	if len(sink.events) != 5 {
		t.Fatalf("sink should see all 5 emitted events, got %d", len(sink.events))
	}
}

func TestInitialEventsLoadedAndAppended(t *testing.T) {
	col := baseCollector()
	clk := &fakeClock{t: time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)}
	old := []model.Event{{Time: clk.t.Add(-time.Hour), Kind: "up", Port: 1234, Proto: "tcp", Process: "old.exe"}}
	sink := &fakeSink{}
	m := New(Config{Collector: col, Sink: sink, SystemRoot: `C:\Windows`, Now: clk.now, MaxEvents: 500, InitialEvents: old})
	if ev := m.Events(); len(ev) != 1 || ev[0].Process != "old.exe" {
		t.Fatalf("initial events not loaded: %+v", ev)
	}
	m.Step()
	col.listeners = append(col.listeners, model.Listener{Proto: "tcp", Addr: "127.0.0.1", Port: 6060, PID: 400})
	col.procs[400] = nodeProc()
	m.Step()
	ev := m.Events()
	if len(ev) != 2 || ev[1].Port != 6060 {
		t.Fatalf("events: %+v", ev)
	}
	if len(sink.events) != 1 {
		t.Fatalf("sink events=%d want 1", len(sink.events))
	}
}
