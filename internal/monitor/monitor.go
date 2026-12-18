// Package monitor 负责把采集到的监听表合并为服务列表，并对两次采集做 diff 生成上下线事件。
package monitor

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"portdock/internal/filter"
	"portdock/internal/model"
)

const (
	UnknownProcess = "未知进程"
	defaultMaxEv   = 500
)

// Collector 采集一次本机 TCP 监听表与相关进程信息。
type Collector interface {
	Collect() ([]model.Listener, map[uint32]model.ProcInfo, error)
}

// Sink 接收需要持久化的事件。
type Sink interface {
	AppendEvent(model.Event) error
}

// Config 是 Monitor 的构造参数。
type Config struct {
	Collector     Collector
	Sink          Sink
	Ignored       []string
	SystemRoot    string
	Now           func() time.Time
	MaxEvents     int
	InitialEvents []model.Event
}

// Monitor 维护最近一次快照、最近事件与已观测服务集合。
type Monitor struct {
	mu         sync.Mutex
	col        Collector
	sink       Sink
	ignored    []string
	systemRoot string
	now        func() time.Time
	maxEvents  int

	prev        map[string]model.Service
	services    []model.Service
	events      []model.Event
	lastUpdated time.Time
	seeded      bool
}

// New 构造 Monitor；缺省值：Now=time.Now，MaxEvents=500。
func New(cfg Config) *Monitor {
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	maxEv := cfg.MaxEvents
	if maxEv <= 0 {
		maxEv = defaultMaxEv
	}
	m := &Monitor{
		col:        cfg.Collector,
		sink:       cfg.Sink,
		ignored:    append([]string(nil), cfg.Ignored...),
		systemRoot: cfg.SystemRoot,
		now:        now,
		maxEvents:  maxEv,
		prev:       map[string]model.Service{},
		services:   []model.Service{},
		events:     []model.Event{},
	}
	if len(cfg.InitialEvents) > 0 {
		evs := append([]model.Event(nil), cfg.InitialEvents...)
		if len(evs) > maxEv {
			evs = evs[len(evs)-maxEv:]
		}
		m.events = evs
	}
	return m
}

// Step 执行一次采集、合并与 diff，返回当前服务列表（按端口升序）。
func (m *Monitor) Step() []model.Service {
	m.mu.Lock()
	defer m.mu.Unlock()

	listeners, procs, err := m.col.Collect()
	if err != nil {
		return cloneServices(m.services)
	}
	cur := buildServices(listeners, procs, m.ignored, m.systemRoot)
	now := m.now()

	if m.seeded {
		var evs []model.Event
		// 下线：之前有、现在没有；因忽略名单导致消失的不产生下线事件。
		for _, k := range sortedKeys(m.prev, cur, false) {
			s := m.prev[k]
			if filter.IsIgnored(m.ignored, model.ProcInfo{Name: s.Process, Exe: s.Exe}) {
				continue
			}
			evs = append(evs, model.Event{
				Time: now, Kind: "down", Port: s.Port, Proto: s.Proto,
				Process: s.Process, Exe: s.Exe, PID: s.PID, Addr: firstAddr(s.Addrs),
			})
		}
		// 上线：现在有、之前没有。
		for _, k := range sortedKeys(cur, m.prev, true) {
			s := cur[k]
			evs = append(evs, model.Event{
				Time: now, Kind: "up", Port: s.Port, Proto: s.Proto,
				Process: s.Process, Exe: s.Exe, PID: s.PID, Addr: firstAddr(s.Addrs),
			})
		}
		for _, e := range evs {
			m.events = append(m.events, e)
			if m.sink != nil {
				_ = m.sink.AppendEvent(e)
			}
		}
		if len(m.events) > m.maxEvents {
			m.events = append([]model.Event(nil), m.events[len(m.events)-m.maxEvents:]...)
		}
	}

	m.prev = cur
	m.services = sortedServices(cur)
	m.lastUpdated = now
	m.seeded = true
	return cloneServices(m.services)
}

// sortedKeys 返回 from 中有而 notIn 中没有的 key，按 (Port, PID, Key) 升序。
func sortedKeys(from, notIn map[string]model.Service, _ bool) []string {
	keys := make([]string, 0, len(from))
	for k := range from {
		if _, ok := notIn[k]; ok {
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := from[keys[i]], from[keys[j]]
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		if a.PID != b.PID {
			return a.PID < b.PID
		}
		return keys[i] < keys[j]
	})
	return keys
}

func buildServices(listeners []model.Listener, procs map[uint32]model.ProcInfo, ignored []string, systemRoot string) map[string]model.Service {
	out := make(map[string]model.Service)
	for _, l := range listeners {
		proto := strings.ToLower(l.Proto)
		if proto == "" {
			proto = "tcp"
		}
		proc, ok := procs[l.PID]
		if !ok {
			proc = model.ProcInfo{PID: l.PID}
		}
		if filter.IsSystem(proc, systemRoot) || filter.IsIgnored(ignored, proc) {
			continue
		}
		key := fmt.Sprintf("%s/%d/%d", proto, l.Port, l.PID)
		addr := strings.TrimSpace(l.Addr)
		svc, exists := out[key]
		if exists {
			if addr != "" && !contains(svc.Addrs, addr) {
				svc.Addrs = append(svc.Addrs, addr)
				sort.Strings(svc.Addrs)
			}
			if proc.MemBytes > svc.MemBytes {
				svc.MemBytes = proc.MemBytes
			}
			out[key] = svc
			continue
		}
		addrs := []string{}
		if addr != "" {
			addrs = append(addrs, addr)
		}
		out[key] = model.Service{
			Key:       key,
			Proto:     proto,
			Port:      l.Port,
			PID:       l.PID,
			Process:   displayName(proc),
			Exe:       proc.Exe,
			Cmdline:   proc.Cmdline,
			Username:  proc.Username,
			StartUnix: proc.CreateTime,
			MemBytes:  proc.MemBytes,
			Addrs:     addrs,
		}
	}
	return out
}

func displayName(p model.ProcInfo) string {
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	if e := strings.TrimSpace(p.Exe); e != "" {
		if b := filepath.Base(e); b != "" && b != "." && b != `\` {
			return b
		}
	}
	return UnknownProcess
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func firstAddr(addrs []string) string {
	if len(addrs) == 0 {
		return ""
	}
	return addrs[0]
}

func sortedServices(m map[string]model.Service) []model.Service {
	out := make([]model.Service, 0, len(m))
	for _, s := range m {
		out = append(out, cloneService(s))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		if out[i].PID != out[j].PID {
			return out[i].PID < out[j].PID
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func cloneService(s model.Service) model.Service {
	s.Addrs = append([]string(nil), s.Addrs...)
	if s.Addrs == nil {
		s.Addrs = []string{}
	}
	return s
}

func cloneServices(in []model.Service) []model.Service {
	out := make([]model.Service, len(in))
	for i, s := range in {
		out[i] = cloneService(s)
	}
	return out
}

// Services 返回最近一次成功采集的服务列表副本。
func (m *Monitor) Services() []model.Service {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneServices(m.services)
}

// Events 返回内存中保留的事件（按时间先后）。
func (m *Monitor) Events() []model.Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]model.Event(nil), m.events...)
}

// SetIgnored 更新忽略名单，下一次 Step 生效。
func (m *Monitor) SetIgnored(ignored []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ignored = append([]string(nil), ignored...)
}

// Ignored 返回当前忽略名单副本。
func (m *Monitor) Ignored() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.ignored...)
}

// LastUpdated 返回最近一次成功采集的时间。
func (m *Monitor) LastUpdated() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastUpdated
}
