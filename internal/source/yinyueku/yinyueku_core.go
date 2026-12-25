package yinyueku

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/source/thirdparty"
	"github.com/lichenxin/lemusic/internal/urlutil"
)

const (
	ua     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	apiURL = "http://yinyueku.cn/api.php"
	sep    = "#"
)

// UserAgent returns the yinyueku Chrome User-Agent.
func UserAgent() string { return ua }

// Headers returns the form content type required by api.php.
func Headers() map[string]string {
	return map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
}

// APIURL returns the api.php endpoint (http, not https).
func APIURL() string { return apiURL }

// MakeID builds the composite id "<source>#<id>#<sign>#<lyric_id>".
func MakeID(usrc, sid, sign, lyricid string) string {
	return usrc + sep + sid + sep + sign + sep + lyricid
}

// ParseID splits a composite id into source, id, sign and lyric_id.
// Missing segments are padded with empty strings.
func ParseID(songID string) []string {
	parts := strings.SplitN(songID, sep, 4)
	out := make([]string, 0, 4)
	out = append(out, parts...)
	for len(out) < 4 {
		out = append(out, "")
	}
	return out
}

// ExtFromURL extracts the audio extension from a direct-link URL suffix.
func ExtFromURL(link string) string {
	return urlutil.ExtFromURL(link)
}

func decodeJSON(body string) (any, bool) {
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, false
	}
	return root, true
}

func valueStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	}
	return ""
}

func jsonStr(m map[string]any, key, def string) string {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	s := valueStr(v)
	if s == "" {
		return def
	}
	return s
}

// ParseSearch parses the top-level JSON array returned by api.php search.
func ParseSearch(body string) []model.SongRow {
	rows := []model.SongRow{}
	root, ok := decodeJSON(body)
	if !ok {
		return rows
	}
	arr, ok := root.([]any)
	if !ok {
		return rows
	}
	for _, it := range arr {
		s, ok := it.(map[string]any)
		if !ok || s == nil {
			continue
		}
		sid := jsonStr(s, "id", "")
		usrc := jsonStr(s, "source", "")
		if sid == "" || usrc == "" {
			continue
		}
		sign := jsonStr(s, "sign", "")
		lyricid := jsonStr(s, "lyric_id", "")
		if lyricid == "" {
			lyricid = sid
		}

		artist := ""
		if ar, ok := s["artist"].([]any); ok {
			for _, a := range ar {
				one := valueStr(a)
				if one == "" {
					continue
				}
				if artist != "" {
					artist = artist + "/"
				}
				artist = artist + one
			}
		}

		rows = append(rows, model.SongRow{
			ID:       MakeID(usrc, sid, sign, lyricid),
			Name:     jsonStr(s, "name", ""),
			Artist:   artist,
			Album:    jsonStr(s, "album", ""),
			Duration: "0",
			Ext:      "",
			SizeText: "",
			Bytes:    0,
			Src:      "yinyueku",
			URL:      "",
		})
	}
	return rows
}

func postForm(ctx context.Context, values url.Values) (string, int, error) {
	headers := Headers()
	headers["User-Agent"] = ua
	return httpx.DoText(ctx, nil, http.MethodPost, APIURL(), headers, values.Encode())
}

// Search calls the api.php search endpoint and returns parsed song rows.
func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	form := url.Values{}
	form.Set("types", "search")
	form.Set("count", strconv.Itoa(limit))
	form.Set("pages", "1")
	form.Set("name", keyword)
	body, status, err := postForm(ctx, form)
	if err != nil {
		return []model.SongRow{}, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, fmt.Errorf("yinyueku search: HTTP %d", status)
	}
	return ParseSearch(body), nil
}

// ParseURL extracts a direct link from the api.php url response. A bare link
// outside a JSON envelope is also accepted.
func ParseURL(body string) string {
	root, ok := decodeJSON(body)
	if ok {
		if m, ok := root.(map[string]any); ok && m != nil {
			link := strings.TrimSpace(jsonStr(m, "url", ""))
			if !strings.HasPrefix(link, "http") {
				return ""
			}
			return link
		}
	}
	raw := strings.TrimSpace(body)
	if strings.HasPrefix(raw, "http") {
		return raw
	}
	return ""
}

func getDirectURL(ctx context.Context, songID string) (string, error) {
	if songID == "" {
		return "", nil
	}
	parts := ParseID(songID)
	usrc := parts[0]
	sid := parts[1]
	sign := parts[2]
	if usrc == "" || sid == "" {
		return "", nil
	}
	form := url.Values{}
	form.Set("types", "url")
	form.Set("id", sid)
	form.Set("source", usrc)
	form.Set("sign", sign)
	body, status, err := postForm(ctx, form)
	if err != nil {
		return "", err
	}
	if !httpx.OK(status) {
		return "", fmt.Errorf("yinyueku url: HTTP %d", status)
	}
	return ParseURL(body), nil
}

// ProbeRow fills direct link, extension, byte size and display size for a row.
// Rows that already have an extension are left untouched.
func ProbeRow(ctx context.Context, row *model.SongRow) {
	if row == nil {
		return
	}
	if row.Ext != "" {
		return
	}
	link, _ := getDirectURL(ctx, row.ID)
	if link == "" {
		return
	}
	row.URL = link
	if ext := ExtFromURL(link); ext != "" {
		row.Ext = ext
	}
	if n := thirdparty.RemoteLen(ctx, link); n > 0 {
		row.Bytes = n
		row.SizeText = model.FmtSize(n)
	}
}

// DirectURL resolves a playable direct link for a composite song id.
func DirectURL(ctx context.Context, songID string) (string, error) {
	link, err := getDirectURL(ctx, songID)
	if err != nil {
		return "", err
	}
	if link == "" {
		return "", fmt.Errorf("yinyueku: no direct url for %s", songID)
	}
	return link, nil
}
