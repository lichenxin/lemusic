package model

import (
	"fmt"
	"strings"
	"sync"
	"unicode"
)

const fileSafeChars = `\/:*?"<>|`

// SanitizeFilename replaces characters that are unsafe in filenames with "_" and trims spaces.
func SanitizeFilename(raw string) string {
	out := raw
	for _, c := range fileSafeChars {
		out = strings.ReplaceAll(out, string(c), "_")
	}
	return strings.TrimFunc(out, unicode.IsSpace)
}

// FormatDuration formats seconds as "4:29"; non-positive -> "-:-".
func FormatDuration(secs int) string {
	if secs <= 0 {
		return "-:-"
	}
	return fmt.Sprintf("%d:%02d", secs/60, secs%60)
}

var (
	nameOrderMu sync.RWMutex
	nameOrder   = "name_artist"

	lyricModeMu sync.RWMutex
	lyricMode   = "both"
)

// SetNameOrder sets the filename order: "name_artist" (default) or "artist_name".
func SetNameOrder(v string) {
	nameOrderMu.Lock()
	defer nameOrderMu.Unlock()
	if v == "artist_name" {
		nameOrder = "artist_name"
	} else {
		nameOrder = "name_artist"
	}
}

// NameOrder returns the current filename order.
func NameOrder() string {
	nameOrderMu.RLock()
	defer nameOrderMu.RUnlock()
	return nameOrder
}

// NameBase returns the unsanitized base name in the current order.
func NameBase(name, artist string) string {
	if NameOrder() == "artist_name" {
		return artist + " - " + name
	}
	return name + " - " + artist
}

// SetLyricMode sets "both" | "orig" | "trans".
func SetLyricMode(v string) {
	lyricModeMu.Lock()
	defer lyricModeMu.Unlock()
	switch v {
	case "orig":
		lyricMode = "orig"
	case "trans":
		lyricMode = "trans"
	default:
		lyricMode = "both"
	}
}

// LyricMode returns the current lyric mode.
func LyricMode() string {
	lyricModeMu.RLock()
	defer lyricModeMu.RUnlock()
	return lyricMode
}

// LabelBase converts a history label ("歌名 - 歌手") into a sanitized base name
// in the requested order.
func LabelBase(label, order string) string {
	k := strings.Index(label, " - ")
	if k < 0 {
		return SanitizeFilename(label)
	}
	n := label[:k]
	a := label[k+3:]
	if order == "artist_name" {
		return SanitizeFilename(a + " - " + n)
	}
	return SanitizeFilename(n + " - " + a)
}

// SongLabel returns the summary label "歌名 - 歌手" for a row, or "" if the row
// lacks the artist field.
func SongLabel(row []string) string {
	if !HasField(row, FArtist) {
		return ""
	}
	return RowName(row) + " - " + RowArtist(row)
}

// BaseOf returns the sanitized base filename for a row, or "" if the row
// lacks the artist field.
func BaseOf(row []string) string {
	if !HasField(row, FArtist) {
		return ""
	}
	return SanitizeFilename(NameBase(RowName(row), RowArtist(row)))
}
