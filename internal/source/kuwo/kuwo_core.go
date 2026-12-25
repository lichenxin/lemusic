package kuwo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
	"github.com/lichenxin/lemusic/internal/source/httpx"
	"github.com/lichenxin/lemusic/internal/urlutil"
)

const (
	ua            = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36"
	searchBase    = "http://www.kuwo.cn/search/searchMusicBykeyWord"
	fileSafeChars = `\/:*?"<>|`
	officialUA    = "okhttp/3.10.0"
	signedURLBase = "http://nmobi.kuwo.cn/mobi.s?f=web&type=convert_url_with_sign"
)

// UserAgent returns the kuwo Chrome User-Agent.
func UserAgent() string { return ua }

// Headers returns kuwo's extra request headers (empty).
func Headers() map[string]string { return map[string]string{} }

// FormatDuration formats seconds as "4:29"; non-positive -> "-:-".
func FormatDuration(secs int) string {
	return model.FormatDuration(secs)
}

// SanitizeFilename replaces unsafe filename characters with "_" and trims.
func SanitizeFilename(raw string) string {
	return model.SanitizeFilename(raw)
}

func fieldOf(text, key string) string {
	needle := key + ":"
	pos := strings.Index(text, needle)
	if pos < 0 {
		return ""
	}
	start := pos + len(needle)
	endpos := len(text)
	if comma := strings.Index(text[start:], ","); comma >= 0 {
		comma += start
		if comma < endpos {
			endpos = comma
		}
	}
	if semicolon := strings.Index(text[start:], ";"); semicolon >= 0 {
		semicolon += start
		if semicolon < endpos {
			endpos = semicolon
		}
	}
	if start >= endpos {
		return ""
	}
	return strings.TrimSpace(text[start:endpos])
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	dots := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '.' {
			dots++
			if dots > 1 {
				return false
			}
		} else if b < '0' || b > '9' {
			return false
		}
	}
	return true
}

// ParseCellSize parses kuwo MINFO sizes like "43.64Mb" into bytes; -1 if unknown.
func ParseCellSize(raw string) int {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return -1
	}
	var factor float64
	switch {
	case strings.HasSuffix(s, "kb"):
		factor = 1024.0
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "mb"):
		factor = 1048576.0
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "gb"):
		factor = 1073741824.0
		s = s[:len(s)-2]
	case strings.HasSuffix(s, "b"):
		factor = 1.0
		s = s[:len(s)-1]
	default:
		return -1
	}
	s = strings.TrimSpace(s)
	if !isNumber(s) {
		return -1
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return -1
	}
	return int(v * factor)
}

func bestField(minfo, key string) string {
	levels := strings.Split(minfo, ";")
	best := -1
	bestValue := ""
	for _, level := range levels {
		size := ParseCellSize(fieldOf(level, "size"))
		if size > best {
			best = size
			bestValue = fieldOf(level, key)
		}
	}
	return bestValue
}

func bestSizeBytes(minfo string) int {
	levels := strings.Split(minfo, ";")
	best := -1
	for _, level := range levels {
		size := ParseCellSize(fieldOf(level, "size"))
		if size > best {
			best = size
		}
	}
	if best < 0 {
		return 0
	}
	return best
}

func normalizeSize(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	if strings.HasSuffix(low, "kb") || strings.HasSuffix(low, "mb") || strings.HasSuffix(low, "gb") {
		return s[:len(s)-2] + " " + strings.ToUpper(s[len(s)-2:])
	}
	return s
}

// ParseSizeBytes parses a size string into bytes; unrecognized -> 0.
func ParseSizeBytes(raw string) int {
	n := ParseCellSize(raw)
	if n < 0 {
		return 0
	}
	return n
}

// ExtFromURL extracts the audio extension from a direct-link URL suffix.
func ExtFromURL(link string) string {
	return urlutil.ExtFromURL(link)
}

// SearchURL builds the official kuwo search URL.
func SearchURL(keyword string, limit int) string {
	params := [][2]string{
		{"vipver", "1"},
		{"client", "kt"},
		{"ft", "music"},
		{"cluster", "0"},
		{"strategy", "2012"},
		{"encoding", "utf8"},
		{"rformat", "json"},
		{"mobi", "1"},
		{"issubtitle", "1"},
		{"show_copyright_off", "1"},
		{"pn", "0"},
		{"rn", strconv.Itoa(limit)},
		{"all", keyword},
	}
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, url.QueryEscape(p[0])+"="+url.QueryEscape(p[1]))
	}
	return searchBase + "?" + strings.Join(parts, "&")
}

func jsonStr(d map[string]any, key string) string {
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

func jsonInt(d map[string]any, key string) int {
	v, ok := d[key]
	if !ok || v == nil {
		return 0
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
	return 0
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

func parseSong(d map[string]any) (song model.SongRow, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	minfo := jsonStr(d, "MINFO")
	duration := jsonInt(d, "DURATION")
	song = model.SongRow{
		ID:       strings.ReplaceAll(jsonStr(d, "MUSICRID"), "MUSIC_", ""),
		Name:     jsonStr(d, "SONGNAME"),
		Artist:   jsonStr(d, "ARTIST"),
		Album:    jsonStr(d, "ALBUM"),
		Duration: strconv.Itoa(duration),
		Ext:      strings.ToLower(bestField(minfo, "format")),
		SizeText: normalizeSize(bestField(minfo, "size")),
		Bytes:    bestSizeBytes(minfo),
		Src:      "kuwo",
		URL:      "",
	}
	return song, true
}

// ParseSongs parses the official search response abslist; bad entries are skipped.
func ParseSongs(body string) []model.SongRow {
	out := []model.SongRow{}
	root := decodeJSONMap(body)
	if root == nil {
		return out
	}
	rawItems, ok := root["abslist"]
	if !ok {
		return out
	}
	items, ok := rawItems.([]any)
	if !ok {
		return out
	}
	for _, item := range items {
		d, ok := item.(map[string]any)
		if !ok {
			continue
		}
		song, ok := parseSong(d)
		if !ok || song.ID == "" {
			continue
		}
		out = append(out, song)
	}
	return out
}

// Search calls the official kuwo search API and returns SongRow entries.
func Search(ctx context.Context, keyword string, limit int) ([]model.SongRow, error) {
	headers := map[string]string{"User-Agent": ua}
	body, status, err := httpx.GetText(ctx, SearchURL(keyword, limit), headers)
	if err != nil {
		return []model.SongRow{}, err
	}
	if !httpx.OK(status) {
		return []model.SongRow{}, fmt.Errorf("kuwo search: HTTP %d", status)
	}
	return ParseSongs(body), nil
}

func extractURLFromMobi(body string) string {
	lines := splitLines(body)
	for _, rawline := range lines {
		line := strings.TrimSpace(rawline)
		if !strings.HasPrefix(line, "url=") {
			continue
		}
		link := strings.TrimSpace(line[4:])
		cut := len(link)
		if dollar := strings.Index(link, "$"); dollar >= 0 && dollar < cut {
			cut = dollar
		}
		if space := strings.Index(link, " "); space >= 0 && space < cut {
			cut = space
		}
		candidate := strings.TrimSpace(link[:cut])
		if strings.HasPrefix(candidate, "http") {
			return candidate
		}
	}
	return ""
}

// IsTrialPreviewSize reports whether a downloaded size is a known 6-second preview clip.
func IsTrialPreviewSize(sz int) bool {
	return sz == 252992 || sz == 208879
}

func signedSources() []string {
	return []string{
		"kwplayerhd_ar_4.3.0.8_tianbao_T1A_qirui.apk",
		"kwplayercar_ar_6.0.0.9_B_jiakong_vh.apk",
		"kwplayercar_ar_6.0.1.0_apk_keluze.apk",
		"kwplayer_ar_4.4.2.7_B_nuoweida_vh.apk",
	}
}

func signedBr(format string) string {
	if format == "flac" || format == "2000kflac" {
		return "2000kflac"
	}
	if format == "mp3128" || format == "128kmp3" {
		return "128kmp3"
	}
	return "320kmp3"
}

func signedURL(ctx context.Context, songID, format string) string {
	br := signedBr(format)
	client := &http.Client{Timeout: 15 * time.Second}
	got := ""
	for _, source := range signedSources() {
		u := signedURLBase + "&br=" + br + "&rid=" + songID + "&source=" + source + "&user=0"
		body, status, err := httpx.DoText(ctx, client, http.MethodGet, u, map[string]string{"User-Agent": ua}, "")
		if err != nil || !httpx.OK(status) {
			continue
		}
		root := decodeJSONMap(body)
		if root == nil {
			continue
		}
		if jsonInt(root, "code") != 200 {
			continue
		}
		d, ok := root["data"].(map[string]any)
		if !ok || d == nil {
			continue
		}
		link := jsonStr(d, "url")
		if !strings.HasPrefix(link, "http") {
			continue
		}
		if jsonInt(d, "bitrate") <= 1 {
			continue
		}
		got = link
		break
	}
	return got
}

func legacyURL(ctx context.Context, songID, format string) string {
	query := "user=0&corp=kuwo&source=kwplayer_ar_5.1.0.0_B_jiakong_vh.apk&p2p=1&type=convert_url2&sig=0&format=" + format + "&rid=" + songID
	client := &http.Client{Timeout: 20 * time.Second}
	u := "http://mobi.kuwo.cn/mobi.s?f=kuwo&q=" + EncryptQuery(query)
	body, status, err := httpx.DoText(ctx, client, http.MethodGet, u, map[string]string{"User-Agent": officialUA}, "")
	if err != nil || !httpx.OK(status) {
		return ""
	}
	return extractURLFromMobi(body)
}

func officialURL(ctx context.Context, songID, format string) string {
	link := signedURL(ctx, songID, format)
	if link != "" {
		return link
	}
	return legacyURL(ctx, songID, format)
}

func thirdPartyURL(ctx context.Context, songID string) string {
	apis := []string{
		"http://music.nxinxz.com/kw.php?id=" + songID + "&level=lossless&type=json",
		"https://musicapi.haitangw.net/music/kw.php?id=" + songID + "&level=lossless&type=json",
	}
	for _, api := range apis {
		body, status, err := httpx.GetText(ctx, api, map[string]string{"User-Agent": ua})
		if err != nil || !httpx.OK(status) {
			continue
		}
		payload := decodeJSONMap(body)
		if payload == nil {
			continue
		}
		data, _ := payload["data"].(map[string]any)
		if data == nil {
			continue
		}
		link := jsonStr(data, "url")
		if strings.HasPrefix(link, "http") {
			return link
		}
	}
	return ""
}

// DirectURL resolves a playable direct link for the given kuwo song id.
func DirectURL(ctx context.Context, songID string) (string, error) {
	link := officialURL(ctx, songID, "flac")
	if link != "" {
		return link, nil
	}
	link = officialURL(ctx, songID, "mp3")
	if link != "" {
		return link, nil
	}
	link = thirdPartyURL(ctx, songID)
	if link != "" {
		return link, nil
	}
	return "", fmt.Errorf("kuwo: no direct url for %s", songID)
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}
