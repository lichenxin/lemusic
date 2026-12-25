package yinyueku

import (
	"context"
	"net/url"
	"os"
	"strings"

	"github.com/lichenxin/lemusic/internal/source/httpx"
)

const bom = "\uFEFF"

func tagof(line string) string {
	s := line
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) {
		return ""
	}
	if s[i] != '[' {
		return ""
	}
	j := i
	for j < len(s) && s[j] != ']' {
		j++
	}
	if j >= len(s) {
		return ""
	}
	tag := s[i : j+1]
	if strings.Contains(tag, ":") && len(tag) >= 6 {
		k := 1
		for k < len(tag)-1 {
			c := tag[k]
			if c != ':' && c != '.' && (c < '0' || c > '9') {
				return ""
			}
			k++
		}
		return tag
	}
	return ""
}

func aftertag(line, tag string) string {
	idx := strings.Index(line, tag)
	if idx < 0 {
		return ""
	}
	return line[idx+len(tag):]
}

// mergeTranslation merges the translated lines into the original lrc by
// timestamp, placing each translation directly after its original line.
func mergeTranslation(lrc, tlyric string) string {
	if tlyric == "" {
		return lrc
	}
	trans := map[string]string{}
	for _, t := range strings.Split(tlyric, "\n") {
		tag := tagof(t)
		if tag == "" {
			continue
		}
		text := aftertag(t, tag)
		if text == "" {
			continue
		}
		trans[tag] = text
	}
	if len(trans) == 0 {
		return lrc
	}

	var out strings.Builder
	for _, s := range strings.Split(lrc, "\n") {
		if s == "" {
			continue
		}
		out.WriteString(s)
		out.WriteString("\r\n")
		tag := tagof(s)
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

// FetchLyric fetches lyric text for the composite song id, merges translation
// and prepends a BOM. Failure or no lyric -> "".
func FetchLyric(songID string) string {
	parts := ParseID(songID)
	usrc := parts[0]
	sid := parts[1]
	sign := parts[2]
	lyricid := parts[3]
	if lyricid == "" {
		lyricid = sid
	}
	if usrc == "" || lyricid == "" {
		return ""
	}

	form := url.Values{}
	form.Set("types", "lyric")
	form.Set("id", lyricid)
	form.Set("source", usrc)
	form.Set("song", sid)
	form.Set("sign", sign)
	body, status, err := postForm(context.Background(), form)
	if err != nil || !httpx.OK(status) {
		return ""
	}
	root, ok := decodeJSON(body)
	if !ok {
		return ""
	}
	m, ok := root.(map[string]any)
	if !ok || m == nil {
		return ""
	}
	lrc := jsonStr(m, "lyric", "")
	tly := jsonStr(m, "tlyric", "")
	if lrc == "" {
		return ""
	}
	lrc = strings.ReplaceAll(lrc, "\r\n", "\n")
	tly = strings.ReplaceAll(tly, "\r\n", "\n")
	return bom + mergeTranslation(lrc, tly)
}

// SaveLyric fetches lyrics and writes them to targetPath. Returns bytes written.
func SaveLyric(songID, targetPath string) (int, error) {
	text := FetchLyric(songID)
	if text == "" {
		return 0, nil
	}
	if err := os.WriteFile(targetPath, []byte(text), 0644); err != nil {
		return 0, err
	}
	return len(text), nil
}
