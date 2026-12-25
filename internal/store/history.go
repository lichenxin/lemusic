package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// historyMu serializes all history file read-modify-write cycles so concurrent
// download workers and UI actions cannot lose updates.
var historyMu sync.Mutex

const MaxHistoryItems = 500

const (
	HLabel  = 0
	HExt    = 1
	HSize   = 2
	HStatus = 3
	HPath   = 4
	HTime   = 5
)

// HistoryRow is a 6-field history record.
type HistoryRow []string

// HistoryStorePath returns history.json's path.
func HistoryStorePath() string {
	return StorePath("history.json")
}

// LoadHistory reads all rows (newest first). Missing/broken file -> empty.
func LoadHistory() []HistoryRow {
	historyMu.Lock()
	defer historyMu.Unlock()
	return loadHistoryLocked()
}

func loadHistoryLocked() []HistoryRow {
	out := []HistoryRow{}
	data, err := os.ReadFile(ReadPath("history.json"))
	if err != nil {
		return out
	}
	var doc struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return out
	}
	for _, raw := range doc.Items {
		var arr []any
		if err := json.Unmarshal(raw, &arr); err != nil {
			continue
		}
		row := make(HistoryRow, 6)
		for k := 0; k < 6; k++ {
			if k < len(arr) {
				row[k] = anyToString(arr[k])
			}
		}
		out = append(out, row)
	}
	return out
}

func saveAllHistoryLocked(items []HistoryRow) bool {
	if err := os.MkdirAll(AppDir(), 0o755); err != nil {
		return false
	}
	if items == nil {
		items = []HistoryRow{}
	}
	doc := struct {
		Version int          `json:"version"`
		Items   []HistoryRow `json:"items"`
	}{Version: 1, Items: items}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false
	}
	return os.WriteFile(filepath.Clean(HistoryStorePath()), data, 0o644) == nil
}

// AppendHistory prepends rows (newest first) and caps at MaxHistoryItems.
func AppendHistory(rows []HistoryRow) bool {
	if len(rows) == 0 {
		return true
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	cur := loadHistoryLocked()
	out := make([]HistoryRow, 0, len(rows)+len(cur))
	out = append(out, rows...)
	out = append(out, cur...)
	if len(out) > MaxHistoryItems {
		out = out[:MaxHistoryItems]
	}
	return saveAllHistoryLocked(out)
}

// ClearHistory writes an empty history list.
func ClearHistory() bool {
	historyMu.Lock()
	defer historyMu.Unlock()
	return saveAllHistoryLocked([]HistoryRow{})
}

// RemoveHistoryAt deletes one row by current order; out of range -> false.
func RemoveHistoryAt(idx int) bool {
	historyMu.Lock()
	defer historyMu.Unlock()
	cur := loadHistoryLocked()
	if idx < 0 || idx >= len(cur) {
		return false
	}
	out := make([]HistoryRow, 0, len(cur)-1)
	for i, r := range cur {
		if i != idx {
			out = append(out, r)
		}
	}
	return saveAllHistoryLocked(out)
}

// MkHistoryRow builds a 6-field history record.
func MkHistoryRow(label, ext, size, status, path string, secs int) HistoryRow {
	return HistoryRow{label, ext, size, status, path, strconv.Itoa(secs)}
}

// FmtHistoryTime formats a Unix-seconds string as local "2006-01-02 15:04".
func FmtHistoryTime(secs string) string {
	t, err := strconv.Atoi(secs)
	if err != nil || t <= 0 {
		return ""
	}
	return time.Unix(int64(t), 0).Local().Format("2006-01-02 15:04")
}

func historyAt(row HistoryRow, i int, dflt string) string {
	if i < 0 || i >= len(row) {
		return dflt
	}
	return row[i]
}

func HLabelText(row HistoryRow) string  { return historyAt(row, HLabel, "") }
func HExtText(row HistoryRow) string    { return historyAt(row, HExt, "") }
func HSizeText(row HistoryRow) string   { return historyAt(row, HSize, "") }
func HStatusText(row HistoryRow) string { return historyAt(row, HStatus, "") }
func HPathText(row HistoryRow) string   { return historyAt(row, HPath, "") }
func HTimeText(row HistoryRow) string   { return FmtHistoryTime(historyAt(row, HTime, "")) }

// RenameHistoryFiles renames recorded audio files (and sidecar .lrc/.lrcx)
// using basefn(label) -> new base name. Returns [renamed, skipped].
func RenameHistoryFiles(basefn func(string) string) [2]int {
	historyMu.Lock()
	defer historyMu.Unlock()
	items := loadHistoryLocked()
	ok, skip := 0, 0
	for _, r := range items {
		p := HPathText(r)
		if p == "" {
			skip++
			continue
		}
		if !fileExists(p) {
			skip++
			continue
		}
		nb := basefn(HLabelText(r))
		if nb == "" {
			skip++
			continue
		}
		dir := filepath.Dir(p)
		ext := filepath.Ext(p)
		np := filepath.Join(dir, nb+ext)
		if np != p && fileExists(np) {
			skip++
			continue
		}
		moved := true
		if np != p {
			if err := os.Rename(p, np); err != nil {
				moved = false
			}
		}
		if !moved {
			skip++
			continue
		}
		base := filepath.Base(p)
		stem := base[:len(base)-len(filepath.Ext(base))]
		for _, lext := range []string{".lrc", ".lrcx"} {
			ol := filepath.Join(dir, stem+lext)
			nl := filepath.Join(dir, nb+lext)
			if fileExists(ol) && nl != ol && !fileExists(nl) {
				_ = os.Rename(ol, nl)
			}
		}
		if len(r) > HPath {
			r[HPath] = np
		} else {
			for len(r) <= HPath {
				r = append(r, "")
			}
			r[HPath] = np
		}
		ok++
	}
	saveAllHistoryLocked(items)
	return [2]int{ok, skip}
}
