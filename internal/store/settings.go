package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	WorkersMin = 1
	WorkersMax = 16

	LimitMin = 5
	LimitMax = 50
	LimitDef = 20

	// settingsVersion is bumped when a field's default/migration semantics change.
	// v2: default per-source limit changed from 20 to 50.
	// v3: default per-source limit changed back to 20.
	settingsVersion = 3

	VolumeMin = 0
	VolumeMax = 100
	VolumeDef = 80
	LoopMin   = 0
	LoopMax   = 2
	LoopDef   = 1
	FontMin   = 80
	FontMax   = 120
	FontDef   = 100
)

// Settings mirrors dl_settings DlSettings.
type Settings struct {
	Workers        int      `json:"workers"`
	Lyric          bool     `json:"lyric"`
	Limit          int      `json:"limit"`
	Sources        []string `json:"sources"`
	SourcesSet     bool     `json:"sourcesSet"`
	Volume         int      `json:"volume"`
	Loop           int      `json:"loop"`
	Outdir         string   `json:"outdir"`
	CacheDir       string   `json:"cachedir"`
	NameOrder      string   `json:"nameorder"`
	FontScale      int      `json:"fontscale"`
	LyricMode      string   `json:"lyricmode"`
	LocalDir       string   `json:"localdir"`
	LocalRecursive bool     `json:"localrecursive"`
}

// DefaultSettings returns factory defaults.
func DefaultSettings() Settings {
	return Settings{
		Workers:        4,
		Lyric:          true,
		Limit:          LimitDef,
		Sources:        []string{},
		Volume:         VolumeDef,
		Loop:           LoopDef,
		NameOrder:      "name_artist",
		FontScale:      FontDef,
		LyricMode:      "both",
		LocalRecursive: true,
	}
}

func ClampWorkers(n int) int {
	if n < WorkersMin {
		return WorkersMin
	}
	if n > WorkersMax {
		return WorkersMax
	}
	return n
}

func ClampLimit(n int) int {
	if n < LimitMin {
		return LimitMin
	}
	if n > LimitMax {
		return LimitMax
	}
	return n
}

func ClampVolume(n int) int {
	if n < VolumeMin {
		return VolumeMin
	}
	if n > VolumeMax {
		return VolumeMax
	}
	return n
}

func ClampLoop(n int) int {
	if n < LoopMin {
		return LoopMin
	}
	if n > LoopMax {
		return LoopMax
	}
	return n
}

func ClampFontScale(n int) int {
	if n < FontMin {
		return FontMin
	}
	if n > FontMax {
		return FontMax
	}
	return n
}

func ClampNameOrder(v string) string {
	if v == "artist_name" {
		return "artist_name"
	}
	return "name_artist"
}

func ClampLyricMode(v string) string {
	if v == "orig" || v == "trans" {
		return v
	}
	return "both"
}

// SourcesHas reports whether id is present in ids.
func SourcesHas(ids []string, id string) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

// SettingsStorePath returns the settings.json path.
func SettingsStorePath() string {
	return StorePath("settings.json")
}

// LoadSettings reads settings from disk; missing/broken files or fields fall
// back to defaults or clamped values.
func LoadSettings() Settings {
	s := DefaultSettings()
	p := ReadPath("settings.json")
	data, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return s
	}
	fileVersion, _ := rawInt(m, "version")
	if v, ok := rawInt(m, "workers"); ok {
		s.Workers = ClampWorkers(v)
	}
	if v, ok := rawBool(m, "lyric"); ok {
		s.Lyric = v
	}
	if v, ok := rawInt(m, "limit"); ok {
		s.Limit = ClampLimit(v)
	}
	if raw, ok := m["sources"]; ok {
		var arr []any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&arr); err == nil {
			got := []string{}
			for _, item := range arr {
				one := anyToString(item)
				if one != "" {
					got = append(got, one)
				}
			}
			s.Sources = got
		}
	}
	if v, ok := rawBool(m, "sourcesSet"); ok {
		s.SourcesSet = v
	}
	if v, ok := rawInt(m, "volume"); ok {
		s.Volume = ClampVolume(v)
	}
	if v, ok := rawInt(m, "loop"); ok {
		s.Loop = ClampLoop(v)
	}
	if v, ok := rawString(m, "outdir"); ok {
		s.Outdir = v
	}
	if v, ok := rawString(m, "cachedir"); ok {
		s.CacheDir = v
	}
	if v, ok := rawString(m, "nameorder"); ok {
		s.NameOrder = ClampNameOrder(v)
	}
	if v, ok := rawInt(m, "fontscale"); ok {
		s.FontScale = ClampFontScale(v)
	}
	if v, ok := rawString(m, "lyricmode"); ok {
		s.LyricMode = ClampLyricMode(v)
	}
	if v, ok := rawString(m, "localdir"); ok {
		s.LocalDir = v
	}
	if v, ok := rawBool(m, "localrecursive"); ok {
		s.LocalRecursive = v
	}
	// v2 -> v3 migration: the old default limit of 50 becomes 20. Explicit
	// non-default values and v3 files are left untouched.
	if fileVersion < 3 && s.Limit == 50 {
		s.Limit = LimitDef
	}
	return s
}

// SaveSettings clamps and writes settings to the current config directory.
func SaveSettings(s Settings) bool {
	clamped := s
	clamped.Workers = ClampWorkers(s.Workers)
	clamped.Limit = ClampLimit(s.Limit)
	clamped.Volume = ClampVolume(s.Volume)
	clamped.Loop = ClampLoop(s.Loop)
	clamped.FontScale = ClampFontScale(s.FontScale)
	clamped.NameOrder = ClampNameOrder(s.NameOrder)
	clamped.LyricMode = ClampLyricMode(s.LyricMode)
	if clamped.Sources == nil {
		clamped.Sources = []string{}
	}
	if err := os.MkdirAll(AppDir(), 0o755); err != nil {
		return false
	}
	wire := struct {
		Version        int      `json:"version"`
		Workers        int      `json:"workers"`
		Lyric          bool     `json:"lyric"`
		Limit          int      `json:"limit"`
		Sources        []string `json:"sources"`
		SourcesSet     bool     `json:"sourcesSet"`
		Volume         int      `json:"volume"`
		Loop           int      `json:"loop"`
		Outdir         string   `json:"outdir"`
		CacheDir       string   `json:"cachedir"`
		NameOrder      string   `json:"nameorder"`
		FontScale      int      `json:"fontscale"`
		LyricMode      string   `json:"lyricmode"`
		LocalDir       string   `json:"localdir"`
		LocalRecursive bool     `json:"localrecursive"`
	}{
		Version: settingsVersion, Workers: clamped.Workers, Lyric: clamped.Lyric, Limit: clamped.Limit,
		Sources: clamped.Sources, SourcesSet: clamped.SourcesSet,
		Volume: clamped.Volume, Loop: clamped.Loop, Outdir: clamped.Outdir,
		CacheDir:  clamped.CacheDir,
		NameOrder: clamped.NameOrder, FontScale: clamped.FontScale, LyricMode: clamped.LyricMode,
		LocalDir:       clamped.LocalDir,
		LocalRecursive: clamped.LocalRecursive,
	}
	data, err := json.MarshalIndent(wire, "", "  ")
	if err != nil {
		return false
	}
	if err := os.WriteFile(filepath.Clean(SettingsStorePath()), data, 0o644); err != nil {
		return false
	}
	return true
}

func rawInt(m map[string]json.RawMessage, key string) (int, bool) {
	raw, ok := m[key]
	if !ok {
		return 0, false
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	v, err := n.Int64()
	if err != nil {
		f, ferr := n.Float64()
		if ferr != nil {
			return 0, false
		}
		return int(f), true
	}
	return int(v), true
}

func rawBool(m map[string]json.RawMessage, key string) (bool, bool) {
	raw, ok := m[key]
	if !ok {
		return false, false
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return false, false
	}
	return v, true
}

func rawString(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", false
	}
	return v, true
}

func anyToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case nil:
		return ""
	case bool:
		return fmt.Sprintf("%v", x)
	default:
		return fmt.Sprintf("%v", x)
	}
}
