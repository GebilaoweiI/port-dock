package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"portdock/internal/model"
)

func TestResolveDataDirEnvOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data-env")
	t.Setenv("PORTDOCK_DATA_DIR", dir)
	got := ResolveDataDir()
	if got != dir {
		t.Fatalf("ResolveDataDir=%q want %q", got, dir)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("data dir not created: %v", err)
	}
}

func TestLoadSettingsDefaults(t *testing.T) {
	got := LoadSettings(t.TempDir())
	if got.RefreshSeconds != 2 || got.Side != "right" || got.Pos != 0.35 || got.Pinned || got.Ignored == nil || len(got.Ignored) != 0 {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := model.Settings{Ignored: []string{"node", "WeChat", "node", "  ", "NODE"}, Pinned: true, Side: "left", Pos: 0.6, RefreshSeconds: 3}
	if err := SaveSettings(dir, in); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(dir)
	want := model.Settings{Ignored: []string{"node", "WeChat"}, Pinned: true, Side: "left", Pos: 0.6, RefreshSeconds: 3}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
	// 二次保存覆盖原文件不报错
	in.Side = "top"
	if err := SaveSettings(dir, in); err != nil {
		t.Fatalf("second save: %v", err)
	}
	if got := LoadSettings(dir); got.Side != "top" {
		t.Fatalf("side=%q want top", got.Side)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected leftover files: %v", entries)
	}
}

func TestCorruptSettingsFallback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(dir)
	if got.Side != "right" || got.RefreshSeconds != 2 || got.Ignored == nil {
		t.Fatalf("corrupt file should fall back to defaults, got %+v", got)
	}
}

func TestNormalizeSettings(t *testing.T) {
	cases := []model.Settings{
		{Side: "diagonal", Pos: -3, RefreshSeconds: 0, Ignored: []string{" ", "a", "A"}},
		{Side: "", Pos: 9, RefreshSeconds: 999},
	}
	got := NormalizeSettings(cases[0])
	if got.Side != "right" || got.Pos != 0 || got.RefreshSeconds != 2 || !reflect.DeepEqual(got.Ignored, []string{"a"}) {
		t.Fatalf("case0: %+v", got)
	}
	got = NormalizeSettings(cases[1])
	if got.Side != "right" || got.Pos != 1 || got.RefreshSeconds != 60 {
		t.Fatalf("case1: %+v", got)
	}
	for _, side := range []string{"left", "right", "top", "bottom"} {
		if s := NormalizeSettings(model.Settings{Side: side, Pos: 0.5, RefreshSeconds: 2}); s.Side != side {
			t.Fatalf("side %q should be kept, got %q", side, s.Side)
		}
	}
}

func TestEventsAppendAndLoad(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 15, 17, 0, 0, 0, time.Local)
	for i := 0; i < 600; i++ {
		e := model.Event{
			Time:  base.Add(time.Duration(i) * time.Second),
			Kind:  "up",
			Port:  uint16(10000 + i),
			Proto: "tcp",
			PID:   uint32(i), Process: "java.exe",
		}
		if err := AppendEvent(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	// 追加一行坏数据应被跳过
	f, _ := os.OpenFile(filepath.Join(dir, "history.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("{not json\n")
	f.Close()

	got := LoadEvents(dir, 200)
	if len(got) != 200 {
		t.Fatalf("len=%d want 200", len(got))
	}
	if got[0].Port != 10400 || got[199].Port != 10599 {
		t.Fatalf("range wrong: first=%d last=%d", got[0].Port, got[199].Port)
	}
	if !got[0].Time.Equal(base.Add(400 * time.Second)) {
		t.Fatalf("time roundtrip failed: %v", got[0].Time)
	}
	if all := LoadEvents(dir, 0); len(all) != 600 {
		t.Fatalf("max=0 should return all 600, got %d", len(all))
	}
	if tail := LoadEvents(dir, 5); len(tail) != 5 || tail[4].Port != 10599 {
		t.Fatalf("tail wrong: %+v", tail)
	}
}

func TestLoadEventsMissing(t *testing.T) {
	if got := LoadEvents(t.TempDir(), 10); len(got) != 0 {
		t.Fatalf("want empty, got %d", len(got))
	}
}

func TestSettingsJSONShape(t *testing.T) {
	dir := t.TempDir()
	if err := SaveSettings(dir, DefaultSettings()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ignored", "pinned", "side", "pos", "refreshSeconds"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing key %q in %s", k, b)
		}
	}
}
