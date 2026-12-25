package netease

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/source/thirdparty"
	"github.com/lichenxin/lemusic/internal/urlutil"
)

const (
	userAgent  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	baseURL    = "https://music.163.com"
	searchPath = "/weapi/search/get?csrf_token="
	urlPath    = "/weapi/song/enhance/player/url/v1?csrf_token="
	level      = "exhigh"
)

// UserAgent returns the netease Chrome User-Agent.
func UserAgent() string { return userAgent }

// Headers returns the netease request headers (Referer and form Content-Type).
func Headers() map[string]string {
	return map[string]string{
		"Referer":      baseURL + "/",
		"Content-Type": "application/x-www-form-urlencoded",
	}
}

func requestHeaders() map[string]string {
	h := Headers()
	h["User-Agent"] = userAgent
	return h
}

// FmtSize formats a byte count like the legacy cores: "10.32 MB".
func FmtSize(nbytes int) string {
	return model.FmtSize(nbytes)
}

func jsonEncode(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return `""`
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func searchPayload(keyword string, limit int) string {
	return `{"s":` + jsonEncode(keyword) + `,"type":"1","limit":"` + strconv.Itoa(limit) + `","offset":"0"}`
}

func urlPayload(ids []string) string {
	return `{"ids":"[` + strings.Join(ids, ",") + `]","level":"` + level + `","encodeType":"mp3"}`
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

func jsonStr(m map[string]any, key, def string) string {
	if m == nil {
		return def
	}
	s, ok := m[key].(string)
	if !ok {
		return def
	}
	return s
}

func jsonInt(m map[string]any, key string, def int) int {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return int(i)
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
		if i, err := strconv.Atoi(s); err == nil {
			return i
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int(f)
		}
	}
	return def
}

func parseSearchResponse(body string) []model.SongRow {
	rows := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return rows
	}
	if jsonInt(root, "code", -1) != 200 {
		return rows
	}
	res, _ := root["result"].(map[string]any)
	if res == nil {
		return rows
	}
	songs, ok := res["songs"].([]any)
	if !ok {
		return rows
	}
	for _, it := range songs {
		d, ok := it.(map[string]any)
		if !ok {
			continue
		}
		sid := strconv.Itoa(jsonInt(d, "id", 0))
		if sid == "0" || sid == "" {
			continue
		}
		artist := ""
		var ars any = d["artists"]
		if _, ok := ars.([]any); !ok {
			ars = d["ar"]
		}
		if arr, ok := ars.([]any); ok {
			for _, a := range arr {
				ad, ok := a.(map[string]any)
				if !ok {
					continue
				}
				if artist != "" {
					artist = artist + "/"
				}
				artist = artist + jsonStr(ad, "name", "")
			}
		}
		album := ""
		var al any = d["album"]
		if _, ok := al.(map[string]any); !ok {
			al = d["al"]
		}
		if am, ok := al.(map[string]any); ok {
			album = jsonStr(am, "name", "")
		}
		ms := jsonInt(d, "duration", 0)
		if ms == 0 {
			ms = jsonInt(d, "dt", 0)
		}
		rows = append(rows, model.SongRow{
			ID:       sid,
			Name:     jsonStr(d, "name", ""),
			Artist:   artist,
			Album:    album,
			Duration: strconv.Itoa(ms / 1000),
			Ext:      "",
			SizeText: "",
			Bytes:    0,
			Src:      "netease",
			URL:      "",
		})
	}
	return rows
}

type batchEntry struct {
	URL  string
	Size int
}

func parseBatchEntries(body string) map[string]batchEntry {
	out := map[string]batchEntry{}
	root := decodeJSONMap(body)
	if root == nil {
		return out
	}
	data, ok := root["data"].([]any)
	if !ok {
		return out
	}
	for _, it := range data {
		d, ok := it.(map[string]any)
		if !ok {
			continue
		}
		sid := strconv.Itoa(jsonInt(d, "id", 0))
		if sid == "0" {
			continue
		}
		link := jsonStr(d, "url", "")
		if link != "" && !strings.HasPrefix(link, "http") {
			link = ""
		}
		sz := jsonInt(d, "size", 0)
		if link == "" && sz <= 0 {
			continue
		}
		out[sid] = batchEntry{URL: link, Size: sz}
	}
	return out
}

func parseBatchSizes(body string) map[string]int {
	out := map[string]int{}
	for id, e := range parseBatchEntries(body) {
		if e.Size > 0 {
			out[id] = e.Size
		}
	}
	return out
}

func parseDirectURL(body, songID string) string {
	root := decodeJSONMap(body)
	if root == nil {
		return ""
	}
	data, ok := root["data"].([]any)
	if !ok {
		return ""
	}
	for _, it := range data {
		d, ok := it.(map[string]any)
		if !ok {
			continue
		}
		if strconv.Itoa(jsonInt(d, "id", 0)) != songID {
			continue
		}
		return jsonStr(d, "url", "")
	}
	return ""
}

func batchEntries(ctx context.Context, ids []string) map[string]batchEntry {
	out := map[string]batchEntry{}
	payload := urlPayload(ids)
	body, status, err := httpx.DoText(ctx, nil, http.MethodPost, baseURL+urlPath, requestHeaders(), WeapiBody(payload))
	if err != nil || !httpx.OK(status) {
		return out
	}
	return parseBatchEntries(body)
}

// Search calls the netease search API, fills sizes/formats from a single batch
// direct-url request, and returns SongRow entries.
func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	payload := searchPayload(keyword, limit)
	body, status, err := httpx.DoText(ctx, nil, http.MethodPost, baseURL+searchPath, requestHeaders(), WeapiBody(payload))
	if err != nil {
		return []model.SongRow{}, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, fmt.Errorf("netease search: HTTP %d", status)
	}
	rows := parseSearchResponse(body)
	if len(rows) == 0 {
		return rows, nil
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	entries := batchEntries(ctx, ids)
	for i := range rows {
		e, ok := entries[rows[i].ID]
		if !ok || e.URL == "" {
			continue
		}
		ext := urlutil.ExtFromURL(e.URL)
		if ext == "" {
			ext = "mp3"
		}
		rows[i].URL = e.URL
		rows[i].Ext = ext
		if e.Size > 0 {
			rows[i].SizeText = FmtSize(e.Size)
			rows[i].Bytes = e.Size
		}
	}
	return rows, nil
}

// ProbeRow tries the third-party aggregator and fills ext, size and direct URL
// into row in place; on failure the row is left unchanged.
func ProbeRow(ctx context.Context, row *model.SongRow) {
	if row == nil {
		return
	}
	tp, ok := thirdparty.Resolve(ctx, "netease", row.ID)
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

// DirectURL resolves a playable direct link for the given netease song id.
func DirectURL(ctx context.Context, songID string) (string, error) {
	payload := urlPayload([]string{songID})
	body, status, err := httpx.DoText(ctx, nil, http.MethodPost, baseURL+urlPath, requestHeaders(), WeapiBody(payload))
	if err != nil {
		return "", err
	}
	if !httpx.OK(status) {
		return "", fmt.Errorf("netease direct url: HTTP %d", status)
	}
	link := parseDirectURL(body, songID)
	if link == "" {
		return "", fmt.Errorf("netease: no direct url for %s", songID)
	}
	return link, nil
}
