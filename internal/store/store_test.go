package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func isolateConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("APPDATA", dir)
}

func TestSettingsRoundTrip(t *testing.T) {
	isolateConfig(t)

	probe := DefaultSettings()
	probe.Workers = 7
	probe.Lyric = false
	probe.Limit = 35
	if !SaveSettings(probe) {
		t.Fatalf("SaveSettings failed")
	}
	back := LoadSettings()
	if back.Workers != 7 || back.Lyric != false || back.Limit != 35 {
		t.Fatalf("roundtrip mismatch: %+v", back)
	}

	wild := DefaultSettings()
	wild.Workers = 999
	wild.Limit = 999
	wild.Volume = 999
	wild.Loop = 7
	wild.FontScale = 999
	SaveSettings(wild)
	got := LoadSettings()
	if got.Workers != WorkersMax || got.Limit != LimitMax || got.Volume != VolumeMax ||
		got.Loop != LoopMax || got.FontScale != FontMax {
		t.Fatalf("clamp high failed: %+v", got)
	}

	low := DefaultSettings()
	low.Workers = -3
	low.Limit = -3
	low.Volume = -5
	low.Loop = -1
	low.FontScale = 1
	SaveSettings(low)
	got = LoadSettings()
	if got.Workers != WorkersMin || got.Limit != LimitMin || got.Volume != VolumeMin ||
		got.Loop != LoopMin || got.FontScale != FontMin {
		t.Fatalf("clamp low failed: %+v", got)
	}

	src := DefaultSettings()
	src.Sources = []string{"kuwo", "qq"}
	src.SourcesSet = true
	SaveSettings(src)
	b := LoadSettings()
	if !b.SourcesSet || len(b.Sources) != 2 || b.Sources[0] != "kuwo" || b.Sources[1] != "qq" {
		t.Fatalf("sources roundtrip failed: %+v", b)
	}
	if !SourcesHas(b.Sources, "qq") || SourcesHas(b.Sources, "netease") {
		t.Fatalf("SourcesHas failed")
	}

	none := DefaultSettings()
	none.Sources = []string{}
	none.SourcesSet = true
	SaveSettings(none)
	b = LoadSettings()
	if !b.SourcesSet || len(b.Sources) != 0 {
		t.Fatalf("empty sources roundtrip failed: %+v", b)
	}

	fresh := DefaultSettings()
	SaveSettings(fresh)
	b = LoadSettings()
	if b.SourcesSet || len(b.Sources) != 0 {
		t.Fatalf("fresh sources should stay unset: %+v", b)
	}

	ex := DefaultSettings()
	ex.Volume = 35
	ex.Loop = 2
	ex.Outdir = `D:\音乐\我的下载`
	ex.CacheDir = "D:/LeMusicCache"
	ex.NameOrder = "artist_name"
	ex.LyricMode = "trans"
	ex.LocalDir = "/Users/test/Music/本地音乐"
	ex.LocalRecursive = false
	if !SaveSettings(ex) {
		t.Fatalf("SaveSettings(ex) failed")
	}
	eb := LoadSettings()
	if eb.Volume != 35 || eb.Loop != 2 || eb.Outdir != `D:\音乐\我的下载` ||
		eb.CacheDir != "D:/LeMusicCache" ||
		eb.NameOrder != "artist_name" || eb.LyricMode != "trans" || eb.LocalDir != "/Users/test/Music/本地音乐" || eb.LocalRecursive {
		t.Fatalf("extended roundtrip failed: %+v", eb)
	}

	d := DefaultSettings()
	if d.Volume != VolumeDef || d.Loop != LoopDef || d.Outdir != "" || d.Limit != 20 || !d.LocalRecursive {
		t.Fatalf("defaults mismatch: %+v", d)
	}
}

func TestSettingsClamps(t *testing.T) {
	if ClampNameOrder("xxx") != "name_artist" || ClampNameOrder("artist_name") != "artist_name" {
		t.Fatalf("ClampNameOrder failed")
	}
	if ClampFontScale(1) != FontMin || ClampFontScale(999) != FontMax || ClampFontScale(100) != 100 {
		t.Fatalf("ClampFontScale failed")
	}
	if ClampLyricMode("xxx") != "both" || ClampLyricMode("orig") != "orig" {
		t.Fatalf("ClampLyricMode failed")
	}

	isolateConfig(t)
	if err := os.MkdirAll(AppDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"version":1,"workers":9,"lyric":false,"limit":33,"sources":["kuwo"],"sourcesSet":true,"volume":42,"loop":2,"nameorder":"artist_name","lyricmode":"orig"}`)
	if err := os.WriteFile(filepath.Join(AppDir(), "settings.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings()
	if s.Workers != 9 || s.Lyric != false || s.Limit != 33 || s.Volume != 42 || s.Loop != 2 ||
		s.NameOrder != "artist_name" || s.LyricMode != "orig" || !s.SourcesSet || len(s.Sources) != 1 {
		t.Fatalf("settings load failed: %+v", s)
	}
}

func TestLimitDefaultMigration(t *testing.T) {
	isolateConfig(t)
	if err := os.MkdirAll(AppDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	// v1 with the old default 20 stays at the current default 20.
	if err := os.WriteFile(filepath.Join(AppDir(), "settings.json"),
		[]byte(`{"version":1,"limit":20}`), 0o644); err != nil {
		t.Fatal(err)
	}
	oldCfg := LoadSettings()
	if oldCfg.Limit != 20 {
		t.Fatalf("v1 limit=20 should stay 20, got %d", oldCfg.Limit)
	}
	if !oldCfg.LocalRecursive {
		t.Fatalf("old config without localrecursive should default true")
	}
	// v1 with a non-default value stays untouched.
	if err := os.WriteFile(filepath.Join(AppDir(), "settings.json"),
		[]byte(`{"version":1,"limit":35}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings().Limit; got != 35 {
		t.Fatalf("v1 limit=35 should stay 35, got %d", got)
	}
	// v2 with the old default 50 migrates back to 20.
	if err := os.WriteFile(filepath.Join(AppDir(), "settings.json"),
		[]byte(`{"version":2,"limit":50}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings().Limit; got != 20 {
		t.Fatalf("v2 limit=50 should migrate to 20, got %d", got)
	}
	// v2 with a non-default value stays untouched.
	if err := os.WriteFile(filepath.Join(AppDir(), "settings.json"),
		[]byte(`{"version":2,"limit":35}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings().Limit; got != 35 {
		t.Fatalf("v2 limit=35 should stay 35, got %d", got)
	}
	// Saving bumps the file to v3.
	probe := DefaultSettings()
	probe.Limit = 20
	if !SaveSettings(probe) {
		t.Fatal("SaveSettings failed")
	}
	data, err := os.ReadFile(filepath.Join(AppDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if v, _ := m["version"].(float64); int(v) != 3 {
		t.Fatalf("saved version = %v, want 3", m["version"])
	}
	if got := LoadSettings().Limit; got != 20 {
		t.Fatalf("saved v3 limit=20 should roundtrip, got %d", got)
	}
}

func TestHistory(t *testing.T) {
	isolateConfig(t)
	ClearHistory()
	if len(LoadHistory()) != 0 {
		t.Fatal("clear failed")
	}

	AppendHistory([]HistoryRow{MkHistoryRow("A - 甲", "flac", "10.00 MB", "完成", "D:\\m\\A.flac", 1791552000)})
	AppendHistory([]HistoryRow{MkHistoryRow("B - 乙", "mp3", "4.00 MB", "失败：取直链失败", "", 1791552100)})
	AppendHistory([]HistoryRow{MkHistoryRow("C - 丙", "lrc", "-", "完成", "D:\\m\\C.lrc", 1791552200)})
	got := LoadHistory()
	if len(got) != 3 || HLabelText(got[0]) != "C - 丙" || HExtText(got[0]) != "lrc" || HLabelText(got[2]) != "A - 甲" {
		t.Fatalf("history order failed: %+v", got)
	}
	if HPathText(got[1]) != "" || HStatusText(got[1]) != "失败：取直链失败" {
		t.Fatalf("failed row fields wrong")
	}
	if len(HTimeText(got[2])) != 16 {
		t.Fatalf("HTimeText len = %d (%q)", len(HTimeText(got[2])), HTimeText(got[2]))
	}
	if FmtHistoryTime("0") != "" || FmtHistoryTime("坏值") != "" {
		t.Fatalf("bad time should be empty")
	}

	if !RemoveHistoryAt(1) {
		t.Fatal("remove_at(1) failed")
	}
	after := LoadHistory()
	if len(after) != 2 || HLabelText(after[0]) != "C - 丙" || HLabelText(after[1]) != "A - 甲" {
		t.Fatalf("after remove: %+v", after)
	}
	if RemoveHistoryAt(99) {
		t.Fatal("remove_at(99) should fail")
	}

	many := make([]HistoryRow, 0, MaxHistoryItems+5)
	for i := 0; i < MaxHistoryItems+5; i++ {
		many = append(many, MkHistoryRow("item "+itoa(i), "mp3", "1.00 MB", "完成", "p", 1791552000))
	}
	AppendHistory(many)
	capped := LoadHistory()
	if len(capped) != MaxHistoryItems || HLabelText(capped[0]) != "item 0" ||
		HLabelText(capped[MaxHistoryItems-1]) != "item "+itoa(MaxHistoryItems-1) {
		t.Fatalf("cap failed: len=%d first=%q last=%q", len(capped), HLabelText(capped[0]), HLabelText(capped[len(capped)-1]))
	}

	if err := os.WriteFile(HistoryStorePath(), []byte("{ 这不是 json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(LoadHistory()) != 0 {
		t.Fatal("broken history should load empty")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestHistoryConcurrentAppend(t *testing.T) {
	isolateConfig(t)
	ClearHistory()
	const n = 24
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			AppendHistory([]HistoryRow{MkHistoryRow("item "+itoa(i), "mp3", "1 KB", "完成", "p", 1791552000)})
		}(i)
	}
	wg.Wait()
	got := LoadHistory()
	if len(got) != n {
		t.Fatalf("concurrent AppendHistory lost rows: got %d, want %d", len(got), n)
	}
	seen := map[string]bool{}
	for _, row := range got {
		seen[HLabelText(row)] = true
	}
	for i := 0; i < n; i++ {
		if !seen["item "+itoa(i)] {
			t.Fatalf("missing row item %d", i)
		}
	}
}

func TestRenameHistoryFiles(t *testing.T) {
	isolateConfig(t)
	ClearHistory()
	dir := t.TempDir()
	old := filepath.Join(dir, "晴天 - 周杰伦.flac")
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "晴天 - 周杰伦.lrc"), []byte("lrc"), 0o644); err != nil {
		t.Fatal(err)
	}
	AppendHistory([]HistoryRow{MkHistoryRow("晴天 - 周杰伦", "flac", "1 KB", "完成", old, 1791552000)})
	res := RenameHistoryFiles(func(label string) string {
		return "周杰伦 - 晴天"
	})
	if res[0] != 1 || res[1] != 0 {
		t.Fatalf("rename result: %v", res)
	}
	if !fileExists(filepath.Join(dir, "周杰伦 - 晴天.flac")) || !fileExists(filepath.Join(dir, "周杰伦 - 晴天.lrc")) {
		t.Fatalf("renamed files missing")
	}
	rows := LoadHistory()
	if HPathText(rows[0]) != filepath.Join(dir, "周杰伦 - 晴天.flac") {
		t.Fatalf("history path not updated: %q", HPathText(rows[0]))
	}
}
