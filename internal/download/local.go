package download

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/kugou"
	"github.com/lichenxin/lemusic/internal/source/kuwo"
	"github.com/lichenxin/lemusic/internal/source/netease"
	"github.com/lichenxin/lemusic/internal/source/qq"
	"github.com/lichenxin/lemusic/internal/source/yinyueku"
)

// SaveLyricSafe fetches and writes lyrics for job, swallowing all errors
// (returning 0), matching the original savelyricsafe behavior.
func SaveLyricSafe(job model.SongRow, lrcOut, src, lyricMode string) (n int) {
	defer func() {
		if recover() != nil {
			n = 0
		}
	}()
	if lyricMode == "" {
		lyricMode = model.LyricMode()
	}
	switch src {
	case "kugou":
		if v, err := kugou.SaveLyricBy(job, lrcOut); err == nil {
			n = v
		}
	case "netease":
		if v, err := netease.SaveLyricMode(job.ID, lrcOut, lyricMode); err == nil {
			n = v
		}
	case "qq":
		if v, err := qq.SaveLyric(job.ID, lrcOut); err == nil {
			n = v
		}
	case "yinyueku":
		if v, err := yinyueku.SaveLyric(job.ID, lrcOut); err == nil {
			n = v
		}
	default:
		if v, err := kuwo.SaveLyricMode(job.ID, lrcOut, lyricMode); err == nil {
			n = v
		}
	}
	return n
}

// HasFlag reports whether flags contains name.
func HasFlag(flags []string, name string) bool {
	for _, f := range flags {
		if f == name {
			return true
		}
	}
	return false
}

// IsLyricName reports whether a filename is a lyric file (.lrc or .lrcx).
func IsLyricName(s string) bool {
	return strings.HasSuffix(s, ".lrc") || strings.HasSuffix(s, ".lrcx")
}

// MigrateTaggedLRC converts old .lrc files containing kuwo word-timing tags
// into a clean .lrc plus an original .lrcx sidecar (existing sidecars are kept).
// It returns the number of migrated files.
func MigrateTaggedLRC(outDir string) int {
	if outDir == "" {
		return 0
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		s := entry.Name()
		if !strings.HasSuffix(s, ".lrc") {
			continue
		}
		p := filepath.Join(outDir, s)
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		text := string(raw)
		if !strings.Contains(text, "<") {
			continue
		}
		clean := kuwo.StripTagsText(text)
		if clean == "" {
			continue
		}
		side := filepath.Join(outDir, s[:len(s)-4]+".lrcx")
		if !fileExists(side) {
			if err := os.WriteFile(side, []byte(text), 0644); err != nil {
				continue
			}
		}
		if err := os.WriteFile(p, []byte(clean), 0644); err != nil {
			continue
		}
		n++
	}
	return n
}

// FindLocal returns the full path of a downloaded audio file for row in outDir,
// or "". Partial "@"-prefixed files and lyric files are ignored.
func FindLocal(row model.SongRow, outDir string) string {
	info, err := os.Stat(outDir)
	if err != nil || !info.IsDir() {
		return ""
	}
	base := baseOfSong(row)
	if base == "" {
		return ""
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		s := entry.Name()
		if strings.HasPrefix(s, "@") {
			continue
		}
		if len(s) > len(base)+1 && strings.HasPrefix(s, base) {
			if !IsLyricName(s) {
				full := filepath.Join(outDir, s)
				if fileExists(full) {
					return full
				}
			}
		}
	}
	return ""
}

// TrialLocalFile reports whether the local file has a known 6-second preview size.
func TrialLocalFile(full string) bool {
	if full == "" {
		return false
	}
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return false
	}
	return kuwo.IsTrialPreviewSize(int(info.Size()))
}

// ResolveLocals scans outDir once and returns, for each row, the full path of
// an existing non-preview audio file or "".
func ResolveLocals(rows []model.SongRow, outDir string) []string {
	out := make([]string, 0, len(rows))
	names := []string{}
	if info, err := os.Stat(outDir); err == nil && info.IsDir() {
		if entries, err := os.ReadDir(outDir); err == nil {
			for _, entry := range entries {
				s := entry.Name()
				if strings.HasPrefix(s, "@") {
					continue
				}
				if len(s) > 4 && !IsLyricName(s) {
					names = append(names, s)
				}
			}
		}
	}
	for _, row := range rows {
		base := baseOfSong(row)
		hit := ""
		if base != "" {
			for _, s := range names {
				if len(s) > len(base)+1 && strings.HasPrefix(s, base) {
					full := filepath.Join(outDir, s)
					if fileExists(full) && !TrialLocalFile(full) {
						hit = full
						break
					}
				}
			}
		}
		out = append(out, hit)
	}
	return out
}

// ResolveLocals2 prefers manualDir matches and falls back to cacheDir.
func ResolveLocals2(rows []model.SongRow, manualDir, cacheDir string) []string {
	a := ResolveLocals(rows, manualDir)
	b := ResolveLocals(rows, cacheDir)
	for i := range a {
		if a[i] == "" && i < len(b) {
			a[i] = b[i]
		}
	}
	return a
}

// ErrMsg converts an error into a single readable line; empty becomes "未知错误".
func ErrMsg(err error) string {
	if err == nil {
		return "未知错误"
	}
	t := err.Error()
	if t == "" {
		return "未知错误"
	}
	lines := strings.Split(t, "\n")
	if len(lines) > 0 {
		if head := strings.TrimSpace(lines[0]); head != "" {
			return head
		}
	}
	return strings.TrimSpace(t)
}

func atoiLoose(s string) int {
	s = strings.TrimSpace(s)
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return 0
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func fileSize(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return int(info.Size())
}
