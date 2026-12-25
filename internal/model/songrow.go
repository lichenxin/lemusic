package model

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lichenxin/lemusic/internal/parsing"
)

// Field indexes of the wire-format song row.
const (
	FID       = 0
	FName     = 1
	FArtist   = 2
	FAlbum    = 3
	FDuration = 4
	FExt      = 5
	FSizeText = 6
	FBytes    = 7
	FSrc      = 8
	FURL      = 9
)

// SongRow is the structured form used inside the application.
type SongRow struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Duration string `json:"duration"`
	Ext      string `json:"ext"`
	SizeText string `json:"sizeText"`
	Bytes    int    `json:"bytes"`
	Src      string `json:"src"`
	URL      string `json:"url"`
}

// FromRow converts a wire row into a SongRow.
func FromRow(row []string) SongRow {
	return SongRow{
		ID:       RowID(row),
		Name:     RowName(row),
		Artist:   RowArtist(row),
		Album:    RowAlbum(row),
		Duration: RowDuration(row),
		Ext:      RowExt(row),
		SizeText: RowSizeText(row),
		Bytes:    RowBytes(row),
		Src:      RowSrc(row),
		URL:      RowURL(row),
	}
}

// ToRow converts a SongRow back into a wire row.
func (r SongRow) ToRow() []string {
	return []string{
		r.ID, r.Name, r.Artist, r.Album, r.Duration, r.Ext,
		r.SizeText, strconv.Itoa(r.Bytes), r.Src, r.URL,
	}
}

// HasField reports whether row has an element at the given field index.
func HasField(row []string, field int) bool {
	return field >= 0 && field < len(row)
}

func RowID(row []string) string       { return parsing.At(row, FID, "") }
func RowName(row []string) string     { return parsing.At(row, FName, "") }
func RowArtist(row []string) string   { return parsing.At(row, FArtist, "") }
func RowAlbum(row []string) string    { return parsing.At(row, FAlbum, "") }
func RowDuration(row []string) string { return parsing.At(row, FDuration, "") }
func RowExt(row []string) string      { return parsing.At(row, FExt, "") }
func RowSizeText(row []string) string { return parsing.At(row, FSizeText, "") }
func RowBytes(row []string) int       { return parsing.AtInt(row, FBytes, 0) }
func RowSrc(row []string) string      { return parsing.At(row, FSrc, "") }
func RowURL(row []string) string      { return parsing.At(row, FURL, "") }

func RowBytesText(row []string) string { return parsing.At(row, FBytes, "0") }

// SrcID returns the row's source id, defaulting to "kuwo".
func SrcID(row []string) string {
	if s := RowSrc(row); s != "" {
		return s
	}
	return "kuwo"
}

// RowHasSize reports whether the row carries a usable size (format non-empty and bytes > 0).
func RowHasSize(row []string) bool {
	if RowSizeText(row) == "" {
		return false
	}
	return RowBytes(row) > 0
}

// Put writes a field, extending the row with empty strings first.
func Put(row *[]string, field int, v string) {
	for len(*row) <= field {
		*row = append(*row, "")
	}
	(*row)[field] = v
}

func SetID(row *[]string, v string)       { Put(row, FID, v) }
func SetName(row *[]string, v string)     { Put(row, FName, v) }
func SetArtist(row *[]string, v string)   { Put(row, FArtist, v) }
func SetAlbum(row *[]string, v string)    { Put(row, FAlbum, v) }
func SetDuration(row *[]string, v string) { Put(row, FDuration, v) }
func SetExt(row *[]string, v string)      { Put(row, FExt, v) }
func SetSizeText(row *[]string, v string) { Put(row, FSizeText, v) }
func SetBytes(row *[]string, n int)       { Put(row, FBytes, strconv.Itoa(n)) }
func SetSrc(row *[]string, v string)      { Put(row, FSrc, v) }
func SetURL(row *[]string, v string)      { Put(row, FURL, v) }

// MatchFilter implements the search result filter:
// empty query matches all; whitespace separates AND terms; supports
// field prefixes 歌手:/专辑:/歌名: (also artist/album/name/title).
func MatchFilter(row []string, q string) bool {
	query := strings.TrimSpace(q)
	if query == "" {
		return true
	}
	query = strings.ReplaceAll(query, "　", " ")
	for _, w := range strings.Split(query, " ") {
		one := strings.TrimSpace(w)
		if one == "" {
			continue
		}
		field := ""
		val := one
		k := strings.Index(one, ":")
		sepLen := 1
		if k < 0 {
			k = strings.Index(one, "：")
			sepLen = len("：")
		}
		if k > 0 {
			field = strings.ToLower(one[:k])
			val = one[k+sepLen:]
		}
		var hay string
		switch field {
		case "歌手", "artist":
			hay = RowArtist(row)
		case "专辑", "album":
			hay = RowAlbum(row)
		case "歌名", "name", "title":
			hay = RowName(row)
		default:
			hay = RowName(row) + " " + RowArtist(row) + " " + RowAlbum(row)
		}
		if !strings.Contains(strings.ToLower(hay), strings.ToLower(val)) {
			return false
		}
	}
	return true
}

// FmtSize formats a byte count like the legacy cores: "10.32 MB"; KB is truncated to integer.
func FmtSize(nbytes int) string {
	if nbytes <= 0 {
		return ""
	}
	if nbytes >= 1073741824 {
		return fixed2(nbytes, 1073741824, " GB")
	}
	if nbytes >= 1048576 {
		return fixed2(nbytes, 1048576, " MB")
	}
	return fmt.Sprintf("%d KB", nbytes/1024)
}

func fixed2(nbytes, unit int, suffix string) string {
	hundredths := nbytes * 100 / unit
	return fmt.Sprintf("%d.%02d%s", hundredths/100, hundredths%100, suffix)
}
