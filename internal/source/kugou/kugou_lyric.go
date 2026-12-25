package kugou

import (
	"context"
	"encoding/base64"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
)

const (
	krscAPI   = "https://krcs.kugou.com/search?"
	lyricsAPI = "https://lyrics.kugou.com/download?"
)

func decodeLyricContent(b64 string) string {
	if b64 == "" {
		return ""
	}
	trimmed := strings.TrimSpace(b64)
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return ""
		}
	}
	lrc := string(raw)
	if utf8.RuneCountInString(lrc) > 16 {
		return lrc
	}
	return ""
}

func lyricCandidate(body string) (string, string) {
	root := decodeJSONMap(body)
	if root == nil {
		return "", ""
	}
	cands, ok := root["candidates"].([]any)
	if !ok {
		return "", ""
	}
	lid := ""
	akey := ""
	for _, item := range cands {
		cd, ok := item.(map[string]any)
		if !ok || cd == nil {
			continue
		}
		lid = strconv.Itoa(jsonInt(cd, "id", 0))
		akey = jsonStr(cd, "accesskey")
		break
	}
	return lid, akey
}

func FetchLyric(hash, name, artist, durationSec string) string {
	if hash == "" {
		return ""
	}
	q := buildQuery([][2]string{
		{"ver", "1"},
		{"man", "yes"},
		{"client", "mobi"},
		{"keyword", name + " - " + artist},
		{"duration", durationSec},
		{"hash", hash},
	})
	headers := map[string]string{"User-Agent": ua}
	body, status, err := httpx.GetText(context.Background(), krscAPI+q, headers)
	if err != nil || !httpx.OK(status) {
		return ""
	}
	lid, akey := lyricCandidate(body)
	if lid == "" || akey == "" {
		return ""
	}
	target := lyricsAPI + "ver=1&client=pc&id=" + lid + "&accesskey=" + akey + "&fmt=lrc&charset=utf8"
	rbody, rstatus, rerr := httpx.GetText(context.Background(), target, headers)
	if rerr != nil || !httpx.OK(rstatus) {
		return ""
	}
	j2 := decodeJSONMap(rbody)
	if j2 == nil || jsonInt(j2, "status", -1) != 200 {
		return ""
	}
	return decodeLyricContent(jsonStr(j2, "content"))
}

func SaveLyricBy(row model.SongRow, targetPath string) (int, error) {
	if row.Duration == "" {
		return 0, nil
	}
	text := FetchLyric(row.ID, row.Name, row.Artist, row.Duration)
	if text == "" {
		return 0, nil
	}
	if err := os.WriteFile(targetPath, []byte(text), 0644); err != nil {
		return 0, err
	}
	return len(text), nil
}
