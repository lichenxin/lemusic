package qq

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/source/thirdparty"
)

const (
	ua         = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	apiURL     = "https://u.y.qq.com/cgi-bin/musicu.fcg"
	modSearch  = "music.search.SearchCgiService"
	methSearch = "DoSearchForQQMusicMobile"
	modVkey    = "music.vkey.GetVkey"
	methVkey   = "UrlGetVkey"
	cv         = "13020508"
	v          = "13020508"
	uid        = "3931641530"
	guid       = "1000000000"
)

var (
	cachedQ36Mu  sync.Mutex
	cachedQ36Val string
)

// UserAgent returns the QQ Music Chrome User-Agent.
func UserAgent() string { return ua }

// Headers returns QQ Music's extra request headers.
func Headers() map[string]string {
	return map[string]string{
		"Referer":      "https://y.qq.com/",
		"Origin":       "https://y.qq.com",
		"Content-Type": "application/json",
	}
}

func requestHeaders() map[string]string {
	h := Headers()
	h["User-Agent"] = ua
	return h
}

func jsonStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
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

func getStr(m map[string]any, key, def string) string {
	if m == nil {
		return def
	}
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	s, ok := v.(string)
	if !ok {
		return def
	}
	return s
}

func getInt(m map[string]any, key string, def int) int {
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

func getObj(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	o, _ := m[key].(map[string]any)
	return o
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

func quoteJSON(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func anyToString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	}
	return ""
}

func searchID() string {
	t := int64(randInt(1, 20)) * 18014398509481984
	n := int64(randInt(0, 4194304)) * 4294967296
	r := time.Now().Unix() % 86400
	return strconv.FormatInt(t+n+r, 10)
}

// CachedQ36 returns the process-wide cached QIMEI36, registering once on demand
// and falling back to FallbackQ36 when registration fails.
func CachedQ36(ctx context.Context) string {
	cachedQ36Mu.Lock()
	defer cachedQ36Mu.Unlock()
	if cachedQ36Val != "" {
		return cachedQ36Val
	}
	q := RegisterQIMEI(ctx)
	if q == "" {
		q = FallbackQ36
	}
	cachedQ36Val = q
	return q
}

func comm(ct, q36 string) string {
	return `{"ct":` + ct + `,"cv":` + cv + `,"v":` + v + `,"QIMEI36":"` + q36 + `","tmeAppID":"qqmusic","format":"json","inCharset":"-utf-8","outCharset":"-utf-8","uid":"` + uid + `"}`
}

type tier struct {
	prefix    string
	ext       string
	sizeField string
}

func tiers() []tier {
	return []tier{
		{"F000", "flac", "size_flac"},
		{"A000", "ape", "size_ape"},
		{"M800", "mp3", "size_320mp3"},
		{"O600", "ogg", "size_192ogg"},
		{"M500", "mp3", "size_128mp3"},
	}
}

func extFromPrefix(prefix string) string {
	switch prefix {
	case "F000":
		return "flac"
	case "A000":
		return "ape"
	case "O600":
		return "ogg"
	}
	return "mp3"
}

// ParseID splits a composite QQ id into [songmid, quality prefix].
// Missing "#" or an empty prefix defaults to M500.
func ParseID(songID string) []string {
	h := strings.Index(songID, "#")
	if h < 0 {
		return []string{songID, "M500"}
	}
	p := songID[h+1:]
	if p == "" {
		p = "M500"
	}
	return []string{songID[:h], p}
}

// SongMidOf returns the pure song mid part of a composite QQ id.
func SongMidOf(songID string) string {
	return ParseID(songID)[0]
}

func buildSearchBody(keyword string, limit int, searchIDValue, q36 string) string {
	payload := `{"searchid":"` + searchIDValue + `","query":` + quoteJSON(keyword) + `,"search_type":0,"num_per_page":` + strconv.Itoa(limit) + `,"page_num":1,"highlight":1,"grp":1}`
	return `{"comm":` + comm("11", q36) + `,"` + modSearch + "." + methSearch + `":{"module":"` + modSearch + `","method":"` + methSearch + `","param":` + payload + `}}`
}

// ParseSearch parses a musicu.fcg search response into SongRow entries.
func ParseSearch(body string) []model.SongRow {
	out := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return out
	}
	mod := getObj(root, modSearch+"."+methSearch)
	if mod == nil {
		return out
	}
	data := getObj(mod, "data")
	if data == nil {
		return out
	}
	b := getObj(data, "body")
	if b == nil {
		return out
	}
	rawItems, ok := b["item_song"]
	if !ok {
		return out
	}
	items, ok := rawItems.([]any)
	if !ok {
		return out
	}
	for _, it := range items {
		s, ok := it.(map[string]any)
		if !ok || s == nil {
			continue
		}
		mid := getStr(s, "mid", "")
		if mid == "" {
			continue
		}
		f := getObj(s, "file")
		if f == nil {
			continue
		}
		pay := getObj(s, "pay")
		payDown := 0
		if pay != nil {
			payDown = getInt(pay, "pay_down", 0)
		}

		artist := ""
		if singers, ok := s["singer"].([]any); ok {
			for _, a := range singers {
				ad, ok := a.(map[string]any)
				if !ok || ad == nil {
					continue
				}
				if artist != "" {
					artist += "/"
				}
				artist += getStr(ad, "name", "")
			}
		}
		album := ""
		if al := getObj(s, "album"); al != nil {
			album = getStr(al, "name", "")
		}

		prefix, ext, sizeB := "", "", 0
		for _, t := range tiers() {
			if prefix != "" {
				continue
			}
			sz := getInt(f, t.sizeField, 0)
			if sz > 0 && payDown == 0 {
				prefix = t.prefix
				ext = t.ext
				sizeB = sz
			}
		}
		sizeText := ""
		if sizeB > 0 {
			sizeText = model.FmtSize(sizeB)
		}
		out = append(out, model.SongRow{
			ID:       mid + "#" + prefix,
			Name:     getStr(s, "name", ""),
			Artist:   artist,
			Album:    album,
			Duration: strconv.Itoa(getInt(s, "interval", 0)),
			Ext:      ext,
			SizeText: sizeText,
			Bytes:    sizeB,
			Src:      "qq",
			URL:      "",
		})
	}
	return out
}

func searchOnce(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	body := buildSearchBody(keyword, limit, searchID(), CachedQ36(ctx))
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, apiURL, requestHeaders(), body)
	if err != nil {
		return []model.SongRow{}, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, fmt.Errorf("qq search: HTTP %d", status)
	}
	return ParseSearch(respBody), nil
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// Search searches QQ Music with retries on empty responses (rate-limited q36).
func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	wait := 300 * time.Millisecond
	var lastErr error
	for i := 0; i < 4; i++ {
		rows, err := searchOnce(ctx, keyword, limit)
		if err == nil && len(rows) > 0 {
			return rows, nil
		}
		lastErr = err
		if i < 3 {
			sleepCtx(ctx, wait)
			wait *= 2
		}
	}
	if lastErr != nil {
		return []model.SongRow{}, lastErr
	}
	return []model.SongRow{}, nil
}

func buildVkeyBody(mid, filename, q36 string) string {
	param := `{"guid":"` + guid + `","songmid":["` + mid + `"],"songtype":[0],"uin":"0","loginflag":1,"platform":"20","filename":["` + filename + `"]}`
	return `{"comm":` + comm("19", q36) + `,"` + modVkey + "." + methVkey + `":{"module":"` + modVkey + `","method":"` + methVkey + `","param":` + param + `}}`
}

// ParseVkey parses a UrlGetVkey response into sip + purl; failure -> "".
func ParseVkey(body string) string {
	root := decodeJSONMap(body)
	if root == nil {
		return ""
	}
	mod := getObj(root, modVkey+"."+methVkey)
	if mod == nil {
		return ""
	}
	d := getObj(mod, "data")
	if d == nil {
		return ""
	}
	sip := ""
	if sla, ok := d["sip"].([]any); ok {
		for _, x := range sla {
			if sip == "" {
				sip = anyToString(x)
			}
		}
	}
	purl := ""
	if infos, ok := d["midurlinfo"].([]any); ok {
		for _, it := range infos {
			if purl != "" {
				continue
			}
			info, ok := it.(map[string]any)
			if !ok || info == nil {
				continue
			}
			purl = getStr(info, "purl", "")
		}
	}
	if purl == "" || sip == "" {
		return ""
	}
	return sip + purl
}

func vkey(ctx context.Context, mid, prefix string) string {
	filename := prefix + mid + "." + extFromPrefix(prefix)
	body := buildVkeyBody(mid, filename, CachedQ36(ctx))
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, apiURL, requestHeaders(), body)
	if err != nil || !httpx.OK(status) {
		return ""
	}
	return ParseVkey(respBody)
}

func directPrefixes(want string) []string {
	out := []string{want}
	for _, p := range []string{"M800", "M500"} {
		if p != want {
			out = append(out, p)
		}
	}
	return out
}

// DirectURL resolves a playable direct link for the given QQ composite id,
// falling back through lower quality tiers.
func DirectURL(ctx context.Context, songID string) (string, error) {
	parts := ParseID(songID)
	mid, want := parts[0], parts[1]
	for _, p := range directPrefixes(want) {
		if link := vkey(ctx, mid, p); link != "" {
			return link, nil
		}
	}
	return "", fmt.Errorf("qq: no direct url for %s", songID)
}

// ProbeRow fills third-party direct URL/ext/size into the row in place.
func ProbeRow(ctx context.Context, row *model.SongRow) {
	if row == nil {
		return
	}
	res, ok := thirdparty.Resolve(ctx, "qq", SongMidOf(row.ID))
	if !ok {
		return
	}
	oldExt := row.Ext
	row.Ext = res.Ext
	if res.Size > 0 {
		row.SizeText = model.FmtSize(res.Size)
		row.Bytes = res.Size
	} else if oldExt != res.Ext {
		row.SizeText = ""
		row.Bytes = 0
	}
	row.URL = res.URL
}
