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
	ua          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
	apiURL      = "https://u.y.qq.com/cgi-bin/musicu.fcg"
	modSearch   = "music.search.SearchCgiService"
	methSearch  = "DoSearchForQQMusicMobile"
	methDesktop = "DoSearchForQQMusicDesktop"
	modVkey     = "music.vkey.GetVkey"
	methVkey    = "UrlGetVkey"
	cv          = "13020508"
	v           = "13020508"
	uid         = "3931641530"
	guid        = "1000000000"
)

var (
	cachedQ36Mu     sync.Mutex
	cachedQ36Val    string
	cachedQ36At     time.Time
	cachedQ36Valid  bool
	qqAuthMu        sync.Mutex
	qqAuthDownUntil time.Time
	registerQQ      = registerQIMEIWithAuth
)

const (
	q36FallbackRetry = 30 * time.Second
	qqAuthCooldown   = 10 * time.Minute
	qimeiRegTimeout  = 5 * time.Second
)

func qqAuthUnavailable() bool {
	qqAuthMu.Lock()
	defer qqAuthMu.Unlock()
	return time.Now().Before(qqAuthDownUntil)
}

func markQQAuthDown() {
	qqAuthMu.Lock()
	qqAuthDownUntil = time.Now().Add(qqAuthCooldown)
	qqAuthMu.Unlock()
}

func markQQAuthOK() {
	qqAuthMu.Lock()
	qqAuthDownUntil = time.Time{}
	qqAuthMu.Unlock()
}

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

// q36ForSearch returns a cached QIMEI36 and whether it is only the fallback.
// Successful registrations are cached permanently; failed or rejected ones are
// retried after a cooldown instead of poisoning the process forever.
func q36ForSearch(ctx context.Context) (string, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if qqAuthUnavailable() {
		return FallbackQ36, true
	}
	cachedQ36Mu.Lock()
	defer cachedQ36Mu.Unlock()
	if cachedQ36Val != "" && (cachedQ36Valid || time.Since(cachedQ36At) < q36FallbackRetry) {
		return cachedQ36Val, !cachedQ36Valid
	}
	rctx := ctx
	cancel := func() {}
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > qimeiRegTimeout {
		rctx, cancel = context.WithTimeout(ctx, qimeiRegTimeout)
	}
	q, authFail := registerQQ(rctx)
	cancel()
	if q != "" {
		cachedQ36Val = q
		cachedQ36At = time.Now()
		cachedQ36Valid = true
		markQQAuthOK()
		return q, false
	}
	cachedQ36Val = FallbackQ36
	cachedQ36At = time.Now()
	cachedQ36Valid = false
	if authFail {
		markQQAuthDown()
	}
	return FallbackQ36, true
}

// CachedQ36 returns the process-wide cached QIMEI36, registering on demand and
// falling back to FallbackQ36 when registration fails.
func CachedQ36(ctx context.Context) string {
	q, _ := q36ForSearch(ctx)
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

func desktopSearchURL(nowMs int64) string {
	return apiURL + "?_webcgikey=" + methDesktop + "&_=" + strconv.FormatInt(nowMs, 10)
}

func desktopHeaders() map[string]string {
	h := Headers()
	delete(h, "Content-Type")
	h["Accept"] = "application/json"
	h["Content-Type"] = "application/x-www-form-urlencoded"
	h["Origin"] = "https://i.y.qq.com"
	h["Referer"] = "https://i.y.qq.com"
	h["Accept-Language"] = "zh-CN,zh;q=0.9"
	h["User-Agent"] = ua
	h["sec-ch-ua-platform"] = `"Android"`
	h["sec-ch-ua-mobile"] = "?1"
	return h
}

func buildDesktopSearchBody(keyword string, limit int, searchIDValue string, ts int64) string {
	if limit < 1 {
		limit = 10
	}
	commPart := `{"g_tk":` + strconv.FormatInt(ts, 10) + `,"format":"json","inCharset":"utf-8","outCharset":"utf-8","notice":0,"platform":"h5","needNewCode":1,"ct":23,"cv":0}`
	param := `{"remoteplace":"txt.mqq.all","searchid":` + quoteJSON(searchIDValue) +
		`,"search_type":0,"query":` + quoteJSON(keyword) +
		`,"page_num":1,"num_per_page":` + strconv.Itoa(limit) + `}`
	return `{"comm":` + commPart + `,"req_0":{"method":"` + methDesktop + `","module":"` + modSearch + `","param":` + param + `}}`
}

func desktopSearchID() string {
	return randString(16, "0123456789")
}

// ParseSearch parses a musicu.fcg search response into SongRow entries.
func ParseSearch(body string) []model.SongRow {
	out, _ := parseSearch(body)
	return out
}

func parseSearch(body string) ([]model.SongRow, bool) {
	out := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return out, false
	}
	if _, ok := root["code"]; ok && getInt(root, "code", 0) != 0 {
		return out, false
	}
	mod := getObj(root, modSearch+"."+methSearch)
	if mod == nil {
		return out, false
	}
	if _, ok := mod["code"]; ok && getInt(mod, "code", 0) != 0 {
		return out, false
	}
	data := getObj(mod, "data")
	if data == nil {
		return out, false
	}
	b := getObj(data, "body")
	if b == nil {
		return out, false
	}
	rawItems, ok := b["item_song"]
	if !ok {
		return out, false
	}
	if rawItems == nil {
		return out, true
	}
	items, ok := rawItems.([]any)
	if !ok {
		return out, false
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
		payDown := 0
		if pay := getObj(s, "pay"); pay != nil {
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
	return out, true
}

// ParseDesktopSearch parses the DoSearchForQQMusicDesktop h5 response.
func ParseDesktopSearch(body string) []model.SongRow {
	out, _ := parseDesktopSearch(body)
	return out
}

func parseDesktopSearch(body string) ([]model.SongRow, bool) {
	out := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return out, false
	}
	if _, ok := root["code"]; ok && getInt(root, "code", 0) != 0 {
		return out, false
	}
	req := getObj(root, "req_0")
	if req == nil {
		return out, false
	}
	if _, ok := req["code"]; ok && getInt(req, "code", 0) != 0 {
		return out, false
	}
	data := getObj(req, "data")
	if data == nil {
		return out, false
	}
	b := getObj(data, "body")
	if b == nil {
		return out, false
	}
	songObj := getObj(b, "song")
	if songObj == nil {
		return out, false
	}
	rawList, ok := songObj["list"]
	if !ok {
		return out, false
	}
	if rawList == nil {
		return out, true
	}
	items, ok := rawList.([]any)
	if !ok {
		return out, false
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
		artist := ""
		if singers, ok := s["singer"].([]any); ok {
			for _, a := range singers {
				ad, ok := a.(map[string]any)
				if !ok || ad == nil {
					continue
				}
				name := getStr(ad, "name", "")
				if name == "" {
					continue
				}
				if artist != "" {
					artist += "/"
				}
				artist += name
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
			if sz > 0 {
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
	return out, true
}

func searchDesktopOnce(ctx context.Context, keyword string, limit int) ([]model.SongRow, bool, error) {
	now := time.Now()
	body := buildDesktopSearchBody(keyword, limit, desktopSearchID(), now.Unix())
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, desktopSearchURL(now.UnixMilli()), desktopHeaders(), body)
	if err != nil {
		return []model.SongRow{}, false, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, false, fmt.Errorf("qq search: HTTP %d", status)
	}
	rows, ok := parseDesktopSearch(respBody)
	return rows, ok, nil
}

func searchOnce(ctx context.Context, keyword string, limit int, q36 string) ([]model.SongRow, bool, error) {
	body := buildSearchBody(keyword, limit, searchID(), q36)
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, apiURL, requestHeaders(), body)
	if err != nil {
		return []model.SongRow{}, false, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, false, fmt.Errorf("qq search: HTTP %d", status)
	}
	rows, ok := parseSearch(respBody)
	return rows, ok, nil
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// Search searches QQ Music through the h5 desktop search endpoint, which does
// not require a QIMEI36 fingerprint. Invalid responses are retried once.
func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	var lastErr error
	for i := 0; i < 2; i++ {
		rows, ok, err := searchDesktopOnce(ctx, keyword, limit)
		if err == nil && ok {
			if rows == nil {
				rows = []model.SongRow{}
			}
			return rows, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("qq search: invalid response")
		}
		if i == 0 {
			sleepCtx(ctx, 150*time.Millisecond)
		}
	}
	if lastErr != nil {
		return []model.SongRow{}, lastErr
	}
	return []model.SongRow{}, nil
}

func buildVkeyBodyMulti(mid string, filenames []string, q36 string) string {
	quoted := make([]string, len(filenames))
	for i, f := range filenames {
		quoted[i] = quoteJSON(f)
	}
	param := `{"guid":"` + guid + `","songmid":[` + quoteJSON(mid) + `],"songtype":[0],"uin":"0","loginflag":1,"platform":"20","filename":[` + strings.Join(quoted, ",") + `]}`
	return `{"comm":` + comm("19", q36) + `,"` + modVkey + "." + methVkey + `":{"module":"` + modVkey + `","method":"` + methVkey + `","param":` + param + `}}`
}

func buildVkeyBody(mid, filename, q36 string) string {
	return buildVkeyBodyMulti(mid, []string{filename}, q36)
}

const vkeyResultInvalidQ = 104009

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func parseVkeyResponse(body string, wanted []string) (link string, authFail bool, resultCode int) {
	root := decodeJSONMap(body)
	if root == nil {
		return "", false, 0
	}
	mod := getObj(root, modVkey+"."+methVkey)
	if mod == nil {
		return "", false, 0
	}
	if code := getInt(mod, "code", 0); code == vkeyResultInvalidQ {
		authFail = true
	}
	d := getObj(mod, "data")
	if d == nil {
		return "", authFail, 0
	}
	if rc := getInt(d, "retcode", 0); rc == vkeyResultInvalidQ {
		authFail = true
	}
	sip := ""
	if sla, ok := d["sip"].([]any); ok {
		for _, x := range sla {
			if sip == "" {
				sip = anyToString(x)
			}
		}
	}
	if infos, ok := d["midurlinfo"].([]any); ok {
		for _, it := range infos {
			info, ok := it.(map[string]any)
			if !ok || info == nil {
				continue
			}
			rc := getInt(info, "result", 0)
			if rc == vkeyResultInvalidQ {
				authFail = true
			}
			if rc != 0 && resultCode == 0 {
				resultCode = rc
			}
			purl := getStr(info, "purl", "")
			if purl == "" {
				continue
			}
			if len(wanted) > 0 {
				fn := getStr(info, "filename", "")
				if fn != "" && !containsString(wanted, fn) {
					continue
				}
			}
			if sip == "" {
				continue
			}
			return sip + purl, authFail, rc
		}
	}
	return "", authFail, resultCode
}

// ParseVkey parses a UrlGetVkey response into sip + purl; failure -> "".
func ParseVkey(body string) string {
	link, _, _ := parseVkeyResponse(body, nil)
	return link
}

func vkeyBatch(ctx context.Context, mid string, prefixes []string, q36 string) (string, bool) {
	filenames := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		filenames = append(filenames, p+mid+"."+extFromPrefix(p))
	}
	body := buildVkeyBodyMulti(mid, filenames, q36)
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, apiURL, requestHeaders(), body)
	if err != nil || !httpx.OK(status) {
		return "", false
	}
	link, authFail, _ := parseVkeyResponse(respBody, filenames)
	return link, authFail
}

func vkey(ctx context.Context, mid, prefix string) string {
	q36, fallback := q36ForSearch(ctx)
	if fallback {
		return ""
	}
	link, authFail := vkeyBatch(ctx, mid, []string{prefix}, q36)
	if authFail {
		markQQAuthDown()
	}
	return link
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

// DirectURL resolves a playable direct link for the given QQ composite id.
// All quality prefixes are requested in a single vkey call; if QIMEI auth is
// unavailable or rejected it fails fast so callers can use third-party fallback.
func DirectURL(ctx context.Context, songID string) (string, error) {
	parts := ParseID(songID)
	mid, want := parts[0], parts[1]
	q36, fallback := q36ForSearch(ctx)
	if fallback {
		return "", fmt.Errorf("qq: qimei unavailable")
	}
	link, authFail := vkeyBatch(ctx, mid, directPrefixes(want), q36)
	if authFail {
		markQQAuthDown()
		return "", fmt.Errorf("qq: invalid qimei")
	}
	if link != "" {
		return link, nil
	}
	return "", fmt.Errorf("qq: no direct url for %s", songID)
}

func prefixForExt(ext string) string {
	switch ext {
	case "flac":
		return "F000"
	case "ape":
		return "A000"
	case "ogg":
		return "O600"
	default:
		return "M800"
	}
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
	if res.Ext != "" {
		row.ID = SongMidOf(row.ID) + "#" + prefixForExt(res.Ext)
	}
	if res.Size > 0 {
		row.SizeText = model.FmtSize(res.Size)
		row.Bytes = res.Size
	} else if oldExt != res.Ext {
		row.SizeText = ""
		row.Bytes = 0
	}
	row.URL = res.URL
}
