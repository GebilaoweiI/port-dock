package model

import "time"

// ProcInfo 是一次采集中拿到的进程信息（字段缺失时为零值，不视为错误）。
type ProcInfo struct {
	PID        uint32
	Name       string
	Exe        string
	Cmdline    string
	Username   string
	CreateTime int64 // Unix 秒；0 表示未知
	MemBytes   uint64
}

// Listener 是一条 TCP 监听记录。
type Listener struct {
	Proto string // "tcp"
	Addr  string // 监听地址，如 0.0.0.0、127.0.0.1、::
	Port  uint16
	PID   uint32
}

// Service 是合并、去重后的应用服务条目。
type Service struct {
	Key       string   `json:"key"`
	Proto     string   `json:"proto"`
	Port      uint16   `json:"port"`
	PID       uint32   `json:"pid"`
	Process   string   `json:"process"`
	Exe       string   `json:"exe"`
	Cmdline   string   `json:"cmdline"`
	Username  string   `json:"username"`
	StartUnix int64    `json:"startUnix"`
	MemBytes  uint64   `json:"memBytes"`
	Addrs     []string `json:"addrs"`
}

// Event 是一条上下线事件。
type Event struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"` // "up" | "down"
	Port    uint16    `json:"port"`
	Proto   string    `json:"proto"`
	Process string    `json:"process"`
	Exe     string    `json:"exe"`
	PID     uint32    `json:"pid"`
	Addr    string    `json:"addr"`
}

// Settings 是持久化设置。
type Settings struct {
	Ignored        []string `json:"ignored"`
	Pinned         bool     `json:"pinned"`
	Side           string   `json:"side"`
	Pos            float64  `json:"pos"`
	RefreshSeconds int      `json:"refreshSeconds"`
}
