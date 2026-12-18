// Package store 负责设置与上下线历史的持久化。默认落在 exe 同目录，不可写时回落 %LOCALAPPDATA%\port-dock。
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"portdock/internal/model"
)

const (
	settingsFile = "settings.json"
	historyFile  = "history.jsonl"
	appDirName   = "port-dock"
)

// ResolveDataDir 决定数据目录：环境变量 PORTDOCK_DATA_DIR → exe 同目录（可写时）→ %LOCALAPPDATA%\port-dock。
func ResolveDataDir() string {
	if env := strings.TrimSpace(os.Getenv("PORTDOCK_DATA_DIR")); env != "" {
		_ = os.MkdirAll(env, 0o755)
		return env
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if isWritableDir(dir) {
			return dir
		}
	}
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, appDirName)
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func isWritableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".portdock-write-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// DefaultSettings 返回默认设置。
func DefaultSettings() model.Settings {
	return model.Settings{
		Ignored:        []string{},
		Pinned:         false,
		Side:           "right",
		Pos:            0.35,
		RefreshSeconds: 2,
	}
}

// NormalizeSettings 修正非法或缺失字段，并规范化忽略名单（去空白、去重、保序）。
func NormalizeSettings(s model.Settings) model.Settings {
	switch s.Side {
	case "left", "right", "top", "bottom":
	default:
		s.Side = "right"
	}
	if s.Pos < 0 {
		s.Pos = 0
	}
	if s.Pos > 1 {
		s.Pos = 1
	}
	if s.RefreshSeconds < 1 {
		s.RefreshSeconds = 2
	}
	if s.RefreshSeconds > 60 {
		s.RefreshSeconds = 60
	}
	seen := make(map[string]bool, len(s.Ignored))
	out := make([]string, 0, len(s.Ignored))
	for _, e := range s.Ignored {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		key := strings.ToLower(e)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	s.Ignored = out
	return s
}

// LoadSettings 读取设置；文件缺失或损坏时回落默认值。
func LoadSettings(dir string) model.Settings {
	b, err := os.ReadFile(filepath.Join(dir, settingsFile))
	if err != nil {
		return DefaultSettings()
	}
	var s model.Settings
	if err := json.Unmarshal(b, &s); err != nil {
		return DefaultSettings()
	}
	return NormalizeSettings(s)
}

// SaveSettings 规范化后原子写入 settings.json。
func SaveSettings(dir string, s model.Settings) error {
	s = NormalizeSettings(s)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, settingsFile)); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// AppendEvent 追加一条事件到 history.jsonl。
func AppendEvent(dir string, e model.Event) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, historyFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

// LoadEvents 从 history.jsonl 读取事件，按时间顺序返回最近 max 条；max<=0 返回全部；坏行跳过。
func LoadEvents(dir string, max int) []model.Event {
	f, err := os.Open(filepath.Join(dir, historyFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return nil
	}
	defer f.Close()
	var all []model.Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e model.Event
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		all = append(all, e)
	}
	if max > 0 && len(all) > max {
		all = all[len(all)-max:]
	}
	return all
}
