package netease

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/lichenxin/lemusic/internal/source/httpx"
)

const (
	lyricPath = "/weapi/song/lyric?csrf_token="
	bom       = "\uFEFF"
)

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

func tagOf(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return ""
	}
	if line[i] != '[' {
		return ""
	}
	j := i
	for j < len(line) && line[j] != ']' {
		j++
	}
	if j >= len(line) {
		return ""
	}
	tag := line[i : j+1]
	if strings.Contains(tag, ":") && len(tag) >= 6 {
		for k := 1; k < len(tag)-1; k++ {
			c := tag[k]
			if c != ':' && c != '.' && (c < '0' || c > '9') {
				return ""
			}
		}
		return tag
	}
	return ""
}

func afterTag(line, tag string) string {
	if tag == "" {
		return ""
	}
	for i := 0; i+len(tag) <= len(line); i++ {
		if line[i:i+len(tag)] == tag {
			return line[i+len(tag):]
		}
	}
	return ""
}

// MergeTranslation merges translated lines into the original lyrics, placing
// each translated line right after the original line with the same timestamp.
func MergeTranslation(lrc, tlyric string) string {
	if tlyric == "" {
		return lrc
	}
	trans := map[string]string{}
	for _, t := range splitLines(tlyric) {
		tag := tagOf(t)
		if tag == "" {
			continue
		}
		text := afterTag(t, tag)
		if text == "" {
			continue
		}
		trans[tag] = text
	}
	if len(trans) == 0 {
		return lrc
	}
	var out strings.Builder
	for _, s := range splitLines(lrc) {
		if s == "" {
			continue
		}
		out.WriteString(s)
		out.WriteString("\r\n")
		tag := tagOf(s)
		if tag == "" {
			continue
		}
		if tv, ok := trans[tag]; ok {
			out.WriteString(tag)
			out.WriteString(tv)
			out.WriteString("\r\n")
		}
	}
	return out.String()
}

// ComposeLrc builds the lyric text for mode "both", "orig" or "trans".
func ComposeLrc(lrc, tlyric, mode string) string {
	if lrc == "" {
		return ""
	}
	if mode == "orig" {
		return toCRLF(lrc)
	}
	if tlyric == "" {
		return toCRLF(lrc)
	}
	if mode == "trans" {
		return toCRLF(tlyric)
	}
	return MergeTranslation(lrc, tlyric)
}

func toCRLF(s string) string {
	var out strings.Builder
	for _, ln := range splitLines(s) {
		if ln == "" {
			continue
		}
		out.WriteString(ln)
		out.WriteString("\r\n")
	}
	return out.String()
}

func lyricPayload(songID string) string {
	return `{"id":"` + songID + `","lv":"-1","kv":"-1","tv":"-1","csrf_token":""}`
}

func parseLyricResponse(body string) (lrc, tlyric string, ok bool) {
	root := decodeJSONMap(body)
	if root == nil {
		return "", "", false
	}
	if jsonInt(root, "code", -1) != 200 {
		return "", "", false
	}
	if l, ok := root["lrc"].(map[string]any); ok {
		lrc = jsonStr(l, "lyric", "")
	}
	if t, ok := root["tlyric"].(map[string]any); ok {
		tlyric = jsonStr(t, "lyric", "")
	}
	return lrc, tlyric, true
}

// FetchLyric fetches bilingual lyrics (mode "both"), with BOM; failure -> "".
func FetchLyric(songID string) string {
	return FetchLyricMode(songID, "both")
}

// FetchLyricMode fetches lyrics for the given mode, with BOM; failure -> "".
func FetchLyricMode(songID, mode string) string {
	if songID == "" {
		return ""
	}
	payload := lyricPayload(songID)
	body, status, err := httpx.DoText(context.Background(), nil, http.MethodPost, baseURL+lyricPath, requestHeaders(), WeapiBody(payload))
	if err != nil || !httpx.OK(status) {
		return ""
	}
	lrc, tly, ok := parseLyricResponse(body)
	if !ok || lrc == "" {
		return ""
	}
	lrc = strings.ReplaceAll(lrc, "\r\n", "\n")
	tly = strings.ReplaceAll(tly, "\r\n", "\n")
	return bom + ComposeLrc(lrc, tly, mode)
}

// WriteLyricText writes lyric text to targetPath and returns the written byte
// count; empty text writes nothing and returns 0.
func writeLyricText(text, targetPath string) (int, error) {
	if text == "" {
		return 0, nil
	}
	if err := os.WriteFile(targetPath, []byte(text), 0644); err != nil {
		return 0, err
	}
	return len(text), nil
}

// SaveLyric fetches bilingual lyrics and writes them to targetPath.
func SaveLyric(songID, targetPath string) (int, error) {
	return SaveLyricMode(songID, targetPath, "both")
}

// SaveLyricMode fetches lyrics in mode and writes them to targetPath.
func SaveLyricMode(songID, targetPath, mode string) (int, error) {
	text := FetchLyricMode(songID, mode)
	return writeLyricText(text, targetPath)
}
