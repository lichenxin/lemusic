package thirdparty

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/urlutil"
)

const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"

type Result struct {
	URL  string
	Ext  string
	Size int
}

var NETEASE_LEVELS = []string{"jymaster", "hires", "lossless", "exhigh", "standard"}
var QQ_QUALITIES = []int{14, 13, 12, 11, 10, 9}
var KUGOU_BRS = []string{"2000", "999000"}

func QinglvaiURL(songID, level string) string {
	return "https://music.qinglvai.top/api/index.php?route=/music/url&id=" + songID + "&level=" + level + "&use=play&source=netease"
}

func VkeysURL(mid string, quality int) string {
	return "https://api.vkeys.cn/music/tencent/song/link?mid=" + mid + "&quality=" + strconv.Itoa(quality)
}

func BakaMetingURL(server, id, br string) string {
	return "https://api.baka.plus/meting/?server=" + server + "&type=url&id=" + id + "&br=" + br
}

func HaitangwWYURL(songID, level string) string {
	return "https://musicapi.haitangw.net/music/wy.php?id=" + songID + "&level=" + level + "&type=json"
}

func UserAgent() string { return ua }

func TotalFromRange(cr string) int {
	if cr == "" {
		return -1
	}
	slash := strings.Index(cr, "/")
	if slash < 0 {
		return -1
	}
	tail := strings.TrimSpace(cr[slash+1:])
	if tail == "" || tail == "*" {
		return -1
	}
	for i := 0; i < len(tail); i++ {
		if tail[i] < '0' || tail[i] > '9' {
			return -1
		}
	}
	n, err := strconv.Atoi(tail)
	if err != nil {
		return -1
	}
	return n
}

func RemoteLen(ctx context.Context, url string) int {
	headers := map[string]string{"User-Agent": ua}
	n := 0
	resp, err := httpx.Fetch(ctx, nil, http.MethodHead, url, headers, "")
	if err == nil {
		defer resp.Body.Close()
		if httpx.OK(resp.StatusCode) {
			n, _ = strconv.Atoi(strings.TrimSpace(resp.Header.Get("content-length")))
		}
	}
	if n > 0 {
		return n
	}
	tmp := httpx.NoRedirectClient(20 * time.Second)
	defer tmp.CloseIdleConnections()
	resp2, err := httpx.Fetch(ctx, tmp, http.MethodHead, url, map[string]string{
		"User-Agent": ua,
		"Range":      "bytes=0-0",
	}, "")
	if err != nil {
		return 0
	}
	defer resp2.Body.Close()
	if resp2.StatusCode == http.StatusPartialContent {
		n = TotalFromRange(resp2.Header.Get("content-range"))
	} else if resp2.StatusCode == http.StatusOK {
		n, _ = strconv.Atoi(strings.TrimSpace(resp2.Header.Get("content-length")))
	}
	if n < 0 {
		return 0
	}
	return n
}

func resultFromLink(link string, size int) Result {
	return Result{
		URL:  link,
		Ext:  urlutil.ExtFromURL(link),
		Size: size,
	}
}

func redirectTarget(ctx context.Context, api string) string {
	client := httpx.NoRedirectClient(20 * time.Second)
	defer client.CloseIdleConnections()
	link := ""
	resp, err := httpx.Fetch(ctx, client, http.MethodGet, api, map[string]string{"User-Agent": ua}, "")
	if err == nil {
		defer resp.Body.Close()
		link = strings.TrimSpace(resp.Header.Get("Location"))
		raw, rerr := io.ReadAll(resp.Body)
		if rerr == nil {
			b := strings.TrimSpace(string(raw))
			if link == "" && strings.HasPrefix(b, "{") {
				if root := decodeMap(b); root != nil {
					link = strings.TrimSpace(getStr(root, "url", ""))
				}
			}
		}
	}
	if !strings.HasPrefix(link, "http") {
		return ""
	}
	if link == api {
		return ""
	}
	return link
}

func decodeMap(body string) map[string]any {
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil
	}
	return m
}

func getInt(m map[string]any, key string, def int) int {
	if m == nil {
		return def
	}
	switch v := m[key].(type) {
	case json.Number:
		if n, err := strconv.Atoi(v.String()); err == nil {
			return n
		}
		if f, err := v.Float64(); err == nil {
			return int(f)
		}
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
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

func getStr(m map[string]any, key, def string) string {
	if m == nil {
		return def
	}
	s, ok := m[key].(string)
	if !ok {
		return def
	}
	return s
}

func ParseQinglvai(body string) []string {
	root := decodeMap(body)
	if root == nil {
		return nil
	}
	code := getInt(root, "code", -1)
	if code != 0 {
		return []string{"", "0", strconv.Itoa(code)}
	}
	song := getObj(getObj(root, "data"), "song")
	link := getStr(song, "url", "")
	if !strings.HasPrefix(link, "http") {
		return nil
	}
	return []string{link, strconv.Itoa(getInt(song, "size", 0)), "0"}
}

func ParseVkeys(body string) string {
	root := decodeMap(body)
	if root == nil {
		return ""
	}
	link := getStr(getObj(root, "data"), "url", "")
	if !strings.HasPrefix(link, "http") {
		return ""
	}
	return link
}

func ParseHaitangw(body string) string {
	root := decodeMap(body)
	if root == nil {
		return ""
	}
	link := getStr(getObj(root, "data"), "url", "")
	if !strings.HasPrefix(link, "http") {
		return ""
	}
	return link
}

var neteaseQuotaUntil atomic.Int64

const (
	resolveSuccessTTL    = 10 * time.Minute
	resolveFailTTL       = 8 * time.Second
	qqQualityTimeout     = 3500 * time.Millisecond
	qqResolveBudget      = 8 * time.Second
	kugouResolveBgt      = 6 * time.Second
	remoteLenTimeout     = 3 * time.Second
	vkeysConcurrency     = 2
	neteaseQuotaCooldown = 5 * time.Minute
)

type resolveCacheEntry struct {
	res     Result
	ok      bool
	expires time.Time
}

type resolveInflight struct {
	done chan struct{}
	res  Result
	ok   bool
}

var (
	resolveCacheMu   sync.Mutex
	resolveCacheMap  = map[string]resolveCacheEntry{}
	resolveInflightM = map[string]*resolveInflight{}
	vkeysSem         = make(chan struct{}, vkeysConcurrency)
	fetchText        = getText
	probeLen         = RemoteLen
)

func getText(ctx context.Context, url string) (string, int, error) {
	return httpx.GetText(ctx, url, map[string]string{"User-Agent": ua})
}

func acquireSem(ctx context.Context, sem chan struct{}) bool {
	select {
	case sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func releaseSem(sem chan struct{}) {
	<-sem
}

// ClearCache drops the cached direct-link result for one source/song pair.
func ClearCache(src, songID string) {
	resolveCacheMu.Lock()
	delete(resolveCacheMap, src+"\x00"+songID)
	resolveCacheMu.Unlock()
}

func clearResolveCache() {
	resolveCacheMu.Lock()
	resolveCacheMap = map[string]resolveCacheEntry{}
	resolveInflightM = map[string]*resolveInflight{}
	resolveCacheMu.Unlock()
}

// ResolveURL returns a playable URL and its extension without performing a
// size-probing request. Results are cached and concurrent calls for the same
// key share one lookup.
func ResolveURL(ctx context.Context, src, songID string) (Result, bool) {
	if songID == "" {
		return Result{}, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key := src + "\x00" + songID
	now := time.Now()
	resolveCacheMu.Lock()
	if e, ok := resolveCacheMap[key]; ok && now.Before(e.expires) {
		resolveCacheMu.Unlock()
		if e.ok {
			return e.res, true
		}
		return Result{}, false
	}
	if c, ok := resolveInflightM[key]; ok {
		resolveCacheMu.Unlock()
		select {
		case <-c.done:
			return c.res, c.ok
		case <-ctx.Done():
			return Result{}, false
		}
	}
	c := &resolveInflight{done: make(chan struct{})}
	resolveInflightM[key] = c
	resolveCacheMu.Unlock()

	res, ok := resolveURLUncached(ctx, src, songID)
	resolveCacheMu.Lock()
	c.res, c.ok = res, ok
	if ok || ctx.Err() == nil {
		ttl := resolveSuccessTTL
		if !ok {
			ttl = resolveFailTTL
		}
		resolveCacheMap[key] = resolveCacheEntry{res: res, ok: ok, expires: time.Now().Add(ttl)}
	}
	delete(resolveInflightM, key)
	close(c.done)
	resolveCacheMu.Unlock()
	return res, ok
}

// Resolve resolves a direct link and, when the provider did not supply a size,
// probes the audio URL for its length. The probe is capped with a short timeout.
func Resolve(ctx context.Context, src, songID string) (Result, bool) {
	res, ok := ResolveURL(ctx, src, songID)
	if !ok {
		return Result{}, false
	}
	if res.Size <= 0 {
		if ctx == nil {
			ctx = context.Background()
		}
		rctx := ctx
		cancel := func() {}
		if dl, has := ctx.Deadline(); !has || time.Until(dl) > remoteLenTimeout {
			rctx, cancel = context.WithTimeout(ctx, remoteLenTimeout)
		}
		res.Size = probeLen(rctx, res.URL)
		cancel()
	}
	return res, true
}

func resolveURLUncached(ctx context.Context, src, songID string) (Result, bool) {
	switch src {
	case "netease":
		return NeteaseURL(ctx, songID)
	case "qq":
		return QQURL(ctx, songID)
	case "kugou":
		return KugouURL(ctx, songID)
	}
	return Result{}, false
}

func NeteaseURL(ctx context.Context, songID string) (Result, bool) {
	for _, lv := range NETEASE_LEVELS {
		if time.Now().UnixNano() < neteaseQuotaUntil.Load() {
			break
		}
		api := QinglvaiURL(songID, lv)
		body, status, err := fetchText(ctx, api)
		if err != nil || !httpx.OK(status) {
			continue
		}
		p := ParseQinglvai(body)
		if len(p) == 0 {
			continue
		}
		if p[2] == "42903" {
			neteaseQuotaUntil.Store(time.Now().Add(neteaseQuotaCooldown).UnixNano())
			break
		}
		if p[2] != "0" {
			continue
		}
		size, _ := strconv.Atoi(p[1])
		return resultFromLink(p[0], size), true
	}
	body, status, err := fetchText(ctx, HaitangwWYURL(songID, "jymaster"))
	if err == nil && httpx.OK(status) {
		link := ParseHaitangw(body)
		if link != "" {
			return resultFromLink(link, 0), true
		}
	}
	return Result{}, false
}

func QQURL(ctx context.Context, mid string) (Result, bool) {
	ctx, cancel := context.WithTimeout(ctx, qqResolveBudget)
	defer cancel()
	for _, q := range QQ_QUALITIES {
		if ctx.Err() != nil {
			break
		}
		api := VkeysURL(mid, q)
		if !acquireSem(ctx, vkeysSem) {
			break
		}
		rctx, rcancel := context.WithTimeout(ctx, qqQualityTimeout)
		body, status, err := fetchText(rctx, api)
		rcancel()
		releaseSem(vkeysSem)
		if err != nil || !httpx.OK(status) {
			continue
		}
		if link := ParseVkeys(body); link != "" {
			return resultFromLink(link, 0), true
		}
	}
	return Result{}, false
}

func KugouURL(ctx context.Context, hash string) (Result, bool) {
	ctx, cancel := context.WithTimeout(ctx, kugouResolveBgt)
	defer cancel()
	for _, br := range KUGOU_BRS {
		link := redirectTarget(ctx, BakaMetingURL("kugou", hash, br))
		if link != "" {
			return resultFromLink(link, 0), true
		}
	}
	return Result{}, false
}
