package qq

import (
	"context"
	"encoding/base64"
	"os"
	"strings"

	"github.com/lichenxin/lemusic/internal/source/httpx"
)

const (
	lyricURL     = "https://c.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg"
	lyricReferer = "https://y.qq.com/portal/player.html"
	bom          = "\uFEFF"
)

// ParseLyricResponse decodes a fcg_query_lyric_new JSON response into LRC text
// with a BOM prefix. Failure or missing lyrics -> "".
func ParseLyricResponse(body string) string {
	root := decodeJSONMap(body)
	if root == nil || getInt(root, "retcode", -1) != 0 {
		return ""
	}
	b64 := getStr(root, "lyric", "")
	if b64 == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return ""
	}
	lrc := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if lrc == "" {
		return ""
	}
	if strings.HasPrefix(lrc, bom) {
		return lrc
	}
	return bom + lrc
}

// FetchLyric fetches LRC lyrics for a QQ composite id; failure -> "".
func FetchLyric(songID string) string {
	mid := SongMidOf(songID)
	if mid == "" {
		return ""
	}
	headers := map[string]string{
		"User-Agent": ua,
		"Referer":    lyricReferer,
	}
	url := lyricURL + "?songmid=" + mid + "&format=json&g_tk=5381&loginUin=0&hostUin=0&inCharset=utf8&outCharset=utf-8&notice=0&platform=yqq&needNewCode=0"
	body, status, err := httpx.GetText(context.Background(), url, headers)
	if err != nil || !httpx.OK(status) {
		return ""
	}
	return ParseLyricResponse(body)
}

func saveLyricText(targetPath, text string) (int, error) {
	if text == "" {
		return 0, nil
	}
	if err := os.WriteFile(targetPath, []byte(text), 0644); err != nil {
		return 0, err
	}
	return len(text), nil
}

// SaveLyric fetches lyrics and writes them to targetPath, returning bytes written.
func SaveLyric(songID, targetPath string) (int, error) {
	text := FetchLyric(songID)
	if text == "" {
		return 0, nil
	}
	return saveLyricText(targetPath, text)
}
