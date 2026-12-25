package kugou

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/source/thirdparty"
)

const (
	ua           = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	searchAPI    = "https://mobilecdn.kugou.com/api/v3/search/song?"
	cdnAPI       = "https://trackercdn.kugou.com/i/v2/"
	webSearchAPI = "https://songsearch.kugou.com/song_search_v2?"
)

func UserAgent() string { return ua }

func Headers() map[string]string { return map[string]string{} }

func FmtSize(nbytes int) string {
	return model.FmtSize(nbytes)
}

func buildQuery(params [][2]string) string {
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	return strings.Join(parts, "&")
}

func SearchURL(keyword string, limit int) string {
	return searchAPI + buildQuery([][2]string{
		{"format", "json"},
		{"keyword", keyword},
		{"page", "1"},
		{"pagesize", strconv.Itoa(limit)},
		{"showtype", "1"},
	})
}

func WebSearchURL(keyword string, limit int) string {
	return webSearchAPI + buildQuery([][2]string{
		{"format", "json"},
		{"keyword", keyword},
		{"platform", "WebFilter"},
		{"page", "1"},
		{"pagesize", strconv.Itoa(limit)},
	})
}

func jsonStr(d map[string]any, key string) string {
	if d == nil {
		return ""
	}
	v, ok := d[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func jsonInt(d map[string]any, key string, dflt int) int {
	if d == nil {
		return dflt
	}
	v, ok := d[key]
	if !ok || v == nil {
		return dflt
	}
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return int(n)
		}
		if f, err := t.Float64(); err == nil {
			return int(f)
		}
	case float64:
		return int(t)
	case int:
		return t
	case int64:
		return int(t)
	case string:
		s := strings.TrimSpace(t)
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int(f)
		}
	}
	return dflt
}

func decodeJSONMap(body string) map[string]any {
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil
	}
	m, _ := root.(map[string]any)
	return m
}

func tierOK(s map[string]any, hashKey, sizeKey, payKey, priceKey, privKey string) bool {
	if jsonStr(s, hashKey) == "" {
		return false
	}
	if jsonInt(s, sizeKey, 0) <= 0 {
		return false
	}
	if jsonInt(s, payKey, 0) != 0 {
		return false
	}
	if jsonInt(s, priceKey, 0) != 0 {
		return false
	}
	if jsonInt(s, privKey, 0) != 0 {
		return false
	}
	return true
}

func parseSearchRows(body string) []model.SongRow {
	rows := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return rows
	}
	data, ok := root["data"].(map[string]any)
	if !ok || data == nil {
		return rows
	}
	info, ok := data["info"].([]any)
	if !ok {
		return rows
	}
	for _, item := range info {
		s, ok := item.(map[string]any)
		if !ok || s == nil {
			continue
		}
		h128 := jsonStr(s, "hash")
		if h128 == "" {
			continue
		}

		id := ""
		ext := ""
		sizeb := 0
		switch {
		case tierOK(s, "sqhash", "sqfilesize", "pay_type_sq", "price_sq", "sqprivilege"):
			id = jsonStr(s, "sqhash")
			ext = "flac"
			sizeb = jsonInt(s, "sqfilesize", 0)
		case tierOK(s, "320hash", "320filesize", "pay_type_320", "price_320", "320privilege"):
			id = jsonStr(s, "320hash")
			ext = "mp3"
			sizeb = jsonInt(s, "320filesize", 0)
		case tierOK(s, "hash", "filesize", "pay_type", "price", "privilege"):
			id = h128
			ext = "mp3"
			sizeb = jsonInt(s, "filesize", 0)
		default:
			id = h128
		}

		rows = append(rows, model.SongRow{
			ID:       id,
			Name:     jsonStr(s, "songname"),
			Artist:   jsonStr(s, "singername"),
			Album:    jsonStr(s, "album_name"),
			Duration: strconv.Itoa(jsonInt(s, "duration", 0)),
			Ext:      ext,
			SizeText: FmtSize(sizeb),
			Bytes:    sizeb,
			Src:      "kugou",
			URL:      "",
		})
	}
	return rows
}

func webResMap(ctx context.Context, keyword string, limit int) map[string][]string {
	out := map[string][]string{}
	body, status, err := httpx.GetText(ctx, WebSearchURL(keyword, limit), map[string]string{"User-Agent": UserAgent()})
	if err != nil || !httpx.OK(status) {
		return out
	}
	parsed := ParseWebRes(body)
	if parsed == nil {
		return out
	}
	return parsed
}

func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	headers := map[string]string{"User-Agent": UserAgent()}
	body, status, err := httpx.GetText(ctx, SearchURL(keyword, limit), headers)
	if err != nil {
		return []model.SongRow{}, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, fmt.Errorf("kugou search: HTTP %d", status)
	}
	rows := parseSearchRows(body)
	if len(rows) > 0 {
		MergeWeb(rows, webResMap(ctx, keyword, limit))
	}
	return rows, nil
}

func ParseWebRes(body string) map[string][]string {
	out := map[string][]string{}
	root := decodeJSONMap(body)
	if root == nil {
		return out
	}
	data, ok := root["data"].(map[string]any)
	if !ok || data == nil {
		return out
	}
	lists, ok := data["lists"].([]any)
	if !ok {
		return out
	}
	for _, item := range lists {
		s, ok := item.(map[string]any)
		if !ok || s == nil {
			continue
		}
		h := strings.ToUpper(jsonStr(s, "FileHash"))
		if h == "" {
			continue
		}
		rh := strings.ToUpper(jsonStr(s, "ResFileHash"))
		rs := jsonInt(s, "ResFileSize", 0)
		if rh == "" || rs <= 0 {
			continue
		}
		one := []string{rh, strconv.Itoa(rs), strconv.Itoa(jsonInt(s, "ResBitrate", 0))}
		keys := []string{
			h,
			jsonStr(s, "HQFileHash"),
			jsonStr(s, "SQFileHash"),
		}
		for _, k := range keys {
			kk := strings.ToUpper(k)
			if kk != "" {
				out[kk] = one
			}
		}
	}
	return out
}

func MergeWeb(rows []model.SongRow, webmap map[string][]string) {
	if len(webmap) == 0 {
		return
	}
	for i := range rows {
		row := &rows[i]
		if row.Ext == "" {
			continue
		}
		cur := row.Bytes
		if cur <= 0 {
			continue
		}
		one, ok := webmap[strings.ToUpper(row.ID)]
		if !ok || len(one) < 2 {
			continue
		}
		rs, err := strconv.Atoi(one[1])
		if err != nil || rs <= cur {
			continue
		}
		ext := "flac"
		if len(one) > 2 {
			if br, err := strconv.Atoi(one[2]); err == nil && br > 0 && br <= 320 {
				ext = "mp3"
			}
		}
		row.ID = one[0]
		row.Ext = ext
		row.SizeText = FmtSize(rs)
		row.Bytes = rs
		row.URL = ""
	}
}

func ProbeRow(ctx context.Context, row *model.SongRow) {
	if row == nil || row.Ext != "" {
		return
	}
	tp, ok := thirdparty.Resolve(ctx, "kugou", row.ID)
	if !ok {
		return
	}
	row.Ext = tp.Ext
	if tp.Size > 0 {
		row.SizeText = FmtSize(tp.Size)
		row.Bytes = tp.Size
	}
	row.URL = tp.URL
}

func CDNKey(hash string) string {
	sum := md5.Sum([]byte(hash + "kgcloudv2"))
	return hex.EncodeToString(sum[:])
}

func CDNURL(hash string) string {
	return cdnAPI + "?cdnBackup=1&behavior=download&pid=1&cmd=21&appid=1001&hash=" + hash + "&key=" + CDNKey(hash)
}

func directURLFromMap(d map[string]any) string {
	if d == nil {
		return ""
	}
	if jsonInt(d, "status", -1) != 1 {
		return ""
	}
	urls, ok := d["mp3Url"].([]any)
	if !ok {
		return ""
	}
	for _, raw := range urls {
		var s string
		switch t := raw.(type) {
		case string:
			s = t
		case json.Number:
			s = t.String()
		case float64:
			s = strconv.FormatFloat(t, 'f', -1, 64)
		}
		if s != "" {
			return s
		}
	}
	return ""
}

func parseDirectURL(body string) string {
	return directURLFromMap(decodeJSONMap(body))
}

func DirectURL(ctx context.Context, songID string) (string, error) {
	if songID == "" {
		return "", fmt.Errorf("kugou: empty song id")
	}
	body, status, err := httpx.GetText(ctx, CDNURL(songID), map[string]string{"User-Agent": UserAgent()})
	if err != nil {
		return "", err
	}
	if !httpx.OK(status) {
		return "", fmt.Errorf("kugou cdn: HTTP %d", status)
	}
	root := decodeJSONMap(body)
	if root == nil {
		return "", fmt.Errorf("kugou cdn: invalid response")
	}
	if jsonInt(root, "status", -1) != 1 {
		return "", fmt.Errorf("kugou cdn: unavailable")
	}
	link := directURLFromMap(root)
	if link == "" {
		return "", fmt.Errorf("kugou: no direct url for %s", songID)
	}
	return link, nil
}
