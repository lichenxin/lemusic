package qq

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lichenxin/lemusic/internal/model"
)

func decodeMapT(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, s)
	}
	return m
}

func TestParseIDAndSongMid(t *testing.T) {
	cases := []struct {
		in    string
		parts [2]string
	}{
		{"0039MnYb0qxYhV#F000", [2]string{"0039MnYb0qxYhV", "F000"}},
		{"0039MnYb0qxYhV#M800", [2]string{"0039MnYb0qxYhV", "M800"}},
		{"0039MnYb0qxYhV", [2]string{"0039MnYb0qxYhV", "M500"}},
		{"abc#", [2]string{"abc", "M500"}},
		{"", [2]string{"", "M500"}},
		{"#", [2]string{"", "M500"}},
		{"#F000", [2]string{"", "F000"}},
		{"a#b#c", [2]string{"a", "b#c"}},
		{"##", [2]string{"", "#"}},
	}
	for _, c := range cases {
		got := ParseID(c.in)
		if len(got) != 2 || got[0] != c.parts[0] || got[1] != c.parts[1] {
			t.Errorf("ParseID(%q) = %#v, want %#v", c.in, got, c.parts)
		}
		if mid := SongMidOf(c.in); mid != c.parts[0] {
			t.Errorf("SongMidOf(%q) = %q, want %q", c.in, mid, c.parts[0])
		}
	}
}

func TestUserAgentHeadersAndFallback(t *testing.T) {
	if !strings.Contains(UserAgent(), "Chrome/134.0.0.0") {
		t.Fatalf("unexpected UA: %q", UserAgent())
	}
	h := Headers()
	want := map[string]string{
		"Referer":      "https://y.qq.com/",
		"Origin":       "https://y.qq.com",
		"Content-Type": "application/json",
	}
	if len(h) != len(want) {
		t.Fatalf("headers = %#v", h)
	}
	for k, v := range want {
		if h[k] != v {
			t.Errorf("header %s = %q, want %q", k, h[k], v)
		}
	}
	h["Referer"] = "changed"
	if Headers()["Referer"] != want["Referer"] {
		t.Fatalf("Headers must return a fresh map")
	}
	if FallbackQ36 != "6c9d3cd110abca9b16311cee10001e717614" {
		t.Fatalf("FallbackQ36 changed: %q", FallbackQ36)
	}
}

func TestBuildSearchBody(t *testing.T) {
	keyword := "周杰伦 \"晴天\"\n\t"
	body := buildSearchBody(keyword, 10, "12345", "Q36TEST")
	root := decodeMapT(t, body)

	commObj, ok := root["comm"].(map[string]any)
	if !ok {
		t.Fatalf("missing comm: %#v", root)
	}
	if string(commObj["ct"].(json.Number)) != "11" ||
		string(commObj["cv"].(json.Number)) != "13020508" ||
		string(commObj["v"].(json.Number)) != "13020508" ||
		commObj["QIMEI36"] != "Q36TEST" ||
		commObj["tmeAppID"] != "qqmusic" ||
		commObj["format"] != "json" ||
		commObj["inCharset"] != "-utf-8" ||
		commObj["outCharset"] != "-utf-8" ||
		commObj["uid"] != "3931641530" {
		t.Errorf("comm mismatch: %#v", commObj)
	}

	modKey := modSearch + "." + methSearch
	mod, ok := root[modKey].(map[string]any)
	if !ok {
		t.Fatalf("missing module %s: %#v", modKey, root)
	}
	if mod["module"] != modSearch || mod["method"] != methSearch {
		t.Errorf("module/method mismatch: %#v", mod)
	}
	param, ok := mod["param"].(map[string]any)
	if !ok {
		t.Fatalf("missing param: %#v", mod)
	}
	if param["searchid"] != "12345" || param["query"] != keyword {
		t.Errorf("param query/searchid mismatch: %#v", param)
	}
	if string(param["num_per_page"].(json.Number)) != "10" ||
		string(param["search_type"].(json.Number)) != "0" ||
		string(param["page_num"].(json.Number)) != "1" ||
		string(param["highlight"].(json.Number)) != "1" ||
		string(param["grp"].(json.Number)) != "1" {
		t.Errorf("param numeric fields mismatch: %#v", param)
	}
	if !strings.Contains(body, `\"晴天\"`) || !strings.Contains(body, `\n`) || !strings.Contains(body, `\t`) {
		t.Errorf("keyword not JSON escaped: %s", body)
	}
}

func TestParseSearch(t *testing.T) {
	body := `{
		"music.search.SearchCgiService.DoSearchForQQMusicMobile": {
			"data": {
				"body": {
					"item_song": [
						{
							"mid": "mid1", "name": "晴天", "interval": 269,
							"file": {"size_flac": 50000000, "size_ape": 0, "size_320mp3": 10000000, "size_192ogg": 5000000, "size_128mp3": 3000000},
							"pay": {"pay_down": 0},
							"singer": [{"name": "周杰伦"}, {"name": "费玉清"}],
							"album": {"name": "叶惠美"}
						},
						{
							"mid": "mid2", "name": "付费", "interval": 200,
							"file": {"size_flac": 50000000, "size_320mp3": 10000000},
							"pay": {"pay_down": 1},
							"singer": [{"name": "A"}, {"name": ""}, {"name": "B"}],
							"album": {"name": "Al"}
						},
						{
							"mid": "mid3", "name": "只有128", "interval": "120",
							"file": {"size_flac": 0, "size_128mp3": 3000000},
							"pay": {},
							"singer": [], "album": {}
						},
						{"mid": "", "name": "no mid"},
						"junk",
						{"mid": "mid4", "name": "no file"}
					]
				}
			}
		}
	}`
	rows := ParseSearch(body)
	if len(rows) != 3 {
		t.Fatalf("ParseSearch len = %d, want 3: %#v", len(rows), rows)
	}
	r0 := rows[0]
	if r0.ID != "mid1#F000" || r0.Name != "晴天" || r0.Artist != "周杰伦/费玉清" ||
		r0.Album != "叶惠美" || r0.Duration != "269" || r0.Ext != "flac" ||
		r0.Bytes != 50000000 || r0.SizeText != model.FmtSize(50000000) ||
		r0.Src != "qq" || r0.URL != "" {
		t.Errorf("row0 mismatch: %#v", r0)
	}
	r1 := rows[1]
	if r1.ID != "mid2#" || r1.Artist != "A//B" || r1.Album != "Al" || r1.Duration != "200" ||
		r1.Ext != "" || r1.Bytes != 0 || r1.SizeText != "" || r1.Src != "qq" {
		t.Errorf("row1 mismatch: %#v", r1)
	}
	r2 := rows[2]
	if r2.ID != "mid3#M500" || r2.Duration != "120" || r2.Ext != "mp3" ||
		r2.Bytes != 3000000 || r2.SizeText != model.FmtSize(3000000) || r2.Artist != "" {
		t.Errorf("row2 mismatch: %#v", r2)
	}

	for _, bad := range []string{
		"not json",
		`{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{}}`,
		`{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"data":{"body":{"item_song":{}}}}}`,
	} {
		if got := ParseSearch(bad); len(got) != 0 {
			t.Errorf("ParseSearch(%q) = %#v, want empty", bad, got)
		}
	}
}

func TestBuildDesktopSearchBodyAndURL(t *testing.T) {
	body := buildDesktopSearchBody("周杰伦 \"晴天\"\n", 10, "1234567890123456", 1700000000)
	root := decodeMapT(t, body)
	commObj, ok := root["comm"].(map[string]any)
	if !ok {
		t.Fatalf("missing comm: %#v", root)
	}
	if string(commObj["g_tk"].(json.Number)) != "1700000000" ||
		string(commObj["ct"].(json.Number)) != "23" ||
		string(commObj["cv"].(json.Number)) != "0" ||
		commObj["platform"] != "h5" || commObj["needNewCode"].(json.Number).String() != "1" ||
		commObj["format"] != "json" || commObj["notice"].(json.Number).String() != "0" {
		t.Errorf("comm mismatch: %#v", commObj)
	}
	req := root["req_0"].(map[string]any)
	if req["module"] != modSearch || req["method"] != methDesktop {
		t.Errorf("req_0 module/method mismatch: %#v", req)
	}
	param := req["param"].(map[string]any)
	if param["remoteplace"] != "txt.mqq.all" || param["searchid"] != "1234567890123456" ||
		param["query"] != "周杰伦 \"晴天\"\n" || param["search_type"].(json.Number).String() != "0" ||
		param["page_num"].(json.Number).String() != "1" || param["num_per_page"].(json.Number).String() != "10" {
		t.Errorf("param mismatch: %#v", param)
	}
	u := desktopSearchURL(1700000000123)
	if !strings.HasPrefix(u, apiURL) || !strings.Contains(u, "_webcgikey=DoSearchForQQMusicDesktop") ||
		!strings.Contains(u, "&_=1700000000123") {
		t.Errorf("desktop url = %q", u)
	}
	h := desktopHeaders()
	if h["Referer"] != "https://i.y.qq.com" || h["Origin"] != "https://i.y.qq.com" ||
		h["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Errorf("desktop headers = %#v", h)
	}
}

func TestParseDesktopSearch(t *testing.T) {
	body := `{
		"code": 0,
		"req_0": {
			"code": 0,
			"data": {"body": {"song": {"list": [
				{"mid": "mid1", "name": "付费", "interval": 200,
				 "pay": {"pay_down": 1, "pay_play": 1},
				 "file": {"size_flac": 50000000, "size_320mp3": 10000000},
				 "singer": [{"name": "A"}, {"name": ""}, {"name": "B"}],
				 "album": {"name": "专辑1"}},
				{"mid": "mid2", "name": "免费", "interval": 180,
				 "pay": {"pay_down": 0, "pay_play": 0},
				 "file": {"size_128mp3": 3000000, "size_320mp3": 10000000, "size_flac": 50000000},
				 "singer": [{"name": "周杰伦"}],
				 "album": {"name": "专辑2"}},
				{"mid": "", "name": "no mid"},
				"junk"
			]}}}
		}
	}`
	rows, ok := parseDesktopSearch(body)
	if !ok || len(rows) != 2 {
		t.Fatalf("parseDesktopSearch = (%d rows, ok=%v), want (2, true): %#v", len(rows), ok, rows)
	}
	r0 := rows[0]
	if r0.ID != "mid1#F000" || r0.Ext != "flac" || r0.Bytes != 50000000 || r0.SizeText != model.FmtSize(50000000) ||
		r0.Name != "付费" || r0.Artist != "A/B" || r0.Album != "专辑1" || r0.Duration != "200" || r0.Src != "qq" {
		t.Errorf("paid row mismatch: %#v", r0)
	}
	r1 := rows[1]
	if r1.ID != "mid2#F000" || r1.Ext != "flac" || r1.Bytes != 50000000 ||
		r1.SizeText != model.FmtSize(50000000) || r1.Artist != "周杰伦" || r1.Album != "专辑2" || r1.Duration != "180" {
		t.Errorf("free row mismatch: %#v", r1)
	}

	rows, ok = parseDesktopSearch(`{"code":0,"req_0":{"code":0,"data":{"body":{"song":{"list":[]}}}}}`)
	if !ok || len(rows) != 0 {
		t.Fatalf("empty list = (%d rows, ok=%v), want (0, true)", len(rows), ok)
	}
	for _, bad := range []string{
		"bad json",
		`{"code":-1,"req_0":{"code":0,"data":{"body":{"song":{"list":[]}}}}}`,
		`{"code":0,"req_0":{"code":-1,"data":{"body":{"song":{"list":[]}}}}}`,
		`{"code":0,"req_0":{}}`,
		`{"code":0,"req_0":{"code":0,"data":{"body":{"song":{}}}}}`,
		`{"code":0,"req_0":{"code":0,"data":{"body":{"song":{"list":{}}}}}}`,
	} {
		if got, ok := parseDesktopSearch(bad); ok || len(got) != 0 {
			t.Errorf("parseDesktopSearch(%q) = (%d rows, ok=%v), want (0, false)", bad, len(got), ok)
		}
	}
}

func TestSearchLiveQQDesktop(t *testing.T) {
	if os.Getenv("LEMUSIC_LIVE_QQ") == "" {
		t.Skip("set LEMUSIC_LIVE_QQ=1 to run live QQ desktop search test")
	}
	rows, err := Search(context.Background(), "十年", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("Search returned no rows")
	}
}

func TestParseSearchStatus(t *testing.T) {
	rows, ok := parseSearch(`{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":0,"data":{"body":{"item_song":[]}}}}`)
	if !ok || len(rows) != 0 {
		t.Fatalf("valid empty response = (%d rows, ok=%v), want (0, true)", len(rows), ok)
	}
	rows, ok = parseSearch(`{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":0,"data":{"body":{"item_song":null}}}}`)
	if !ok || len(rows) != 0 {
		t.Fatalf("null item_song = (%d rows, ok=%v), want (0, true)", len(rows), ok)
	}
	rows, ok = parseSearch(`{"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":-1,"data":{"body":{"item_song":[]}}}}`)
	if ok || len(rows) != 0 {
		t.Fatalf("module code -1 = (%d rows, ok=%v), want (0, false)", len(rows), ok)
	}
	rows, ok = parseSearch(`{"code":-1,"music.search.SearchCgiService.DoSearchForQQMusicMobile":{"code":0,"data":{"body":{"item_song":[]}}}}`)
	if ok || len(rows) != 0 {
		t.Fatalf("root code -1 = (%d rows, ok=%v), want (0, false)", len(rows), ok)
	}
	rows, ok = parseSearch(`bad json`)
	if ok || len(rows) != 0 {
		t.Fatalf("bad json = (%d rows, ok=%v), want (0, false)", len(rows), ok)
	}
}

func TestPrefixForExt(t *testing.T) {
	cases := map[string]string{
		"flac": "F000",
		"ape":  "A000",
		"ogg":  "O600",
		"mp3":  "M800",
		"":     "M800",
	}
	for ext, want := range cases {
		if got := prefixForExt(ext); got != want {
			t.Errorf("prefixForExt(%q) = %q, want %q", ext, got, want)
		}
	}
}

func TestExtFromPrefixAndDirectFallback(t *testing.T) {
	cases := map[string]string{
		"F000": "flac",
		"A000": "ape",
		"O600": "ogg",
		"M800": "mp3",
		"M500": "mp3",
		"":     "mp3",
		"X":    "mp3",
	}
	for in, want := range cases {
		if got := extFromPrefix(in); got != want {
			t.Errorf("extFromPrefix(%q) = %q, want %q", in, got, want)
		}
	}
	prefixCases := []struct {
		want string
		list []string
	}{
		{"F000", []string{"F000", "M800", "M500"}},
		{"A000", []string{"A000", "M800", "M500"}},
		{"O600", []string{"O600", "M800", "M500"}},
		{"M800", []string{"M800", "M500"}},
		{"M500", []string{"M500", "M800"}},
	}
	for _, c := range prefixCases {
		got := directPrefixes(c.want)
		if len(got) != len(c.list) {
			t.Errorf("directPrefixes(%q) = %#v, want %#v", c.want, got, c.list)
			continue
		}
		for i := range got {
			if got[i] != c.list[i] {
				t.Errorf("directPrefixes(%q) = %#v, want %#v", c.want, got, c.list)
				break
			}
		}
	}
}

func resetQQAuthForTest() {
	cachedQ36Mu.Lock()
	cachedQ36Val = ""
	cachedQ36At = time.Time{}
	cachedQ36Valid = false
	cachedQ36Mu.Unlock()
	markQQAuthOK()
}

func TestQ36AuthFailureCoolsDownAndFailsFast(t *testing.T) {
	resetQQAuthForTest()
	defer resetQQAuthForTest()
	oldReg := registerQQ
	defer func() { registerQQ = oldReg }()
	calls := 0
	registerQQ = func(ctx context.Context) (string, bool) {
		calls++
		return "", true
	}
	q, fallback := q36ForSearch(context.Background())
	if !fallback || q != FallbackQ36 {
		t.Fatalf("q36ForSearch = (%q, %v), want fallback", q, fallback)
	}
	q2, fallback2 := q36ForSearch(context.Background())
	if !fallback2 || q2 != FallbackQ36 || calls != 1 {
		t.Fatalf("second q36ForSearch = (%q, %v), calls=%d", q2, fallback2, calls)
	}
	if _, err := DirectURL(context.Background(), "mid#F000"); err == nil || !strings.Contains(err.Error(), "qimei unavailable") {
		t.Fatalf("DirectURL with unavailable qimei err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("DirectURL should not retry registration during cooldown, calls=%d", calls)
	}
}

func TestParseVkeyWantedFilenameAndInvalidQ(t *testing.T) {
	body := `{"music.vkey.GetVkey.UrlGetVkey":{"code":0,"data":{
		"sip":["https://sip/"],
		"midurlinfo":[
			{"songmid":"mid1","filename":"F000mid1.flac","purl":"","result":104003},
			{"songmid":"mid1","filename":"M800mid1.mp3","purl":"M800mid1.mp3?v=1","result":0}
		]}}}`
	link, authFail, _ := parseVkeyResponse(body, []string{"F000mid1.flac", "M800mid1.mp3"})
	if link != "https://sip/M800mid1.mp3?v=1" || authFail {
		t.Fatalf("parseVkeyResponse = (%q, authFail=%v)", link, authFail)
	}
	bad := `{"music.vkey.GetVkey.UrlGetVkey":{"code":0,"data":{
		"sip":["https://sip/"],
		"midurlinfo":[{"songmid":"mid1","filename":"F000mid1.flac","purl":"","result":104009}]
	}}}`
	link, authFail, _ = parseVkeyResponse(bad, []string{"F000mid1.flac"})
	if link != "" || !authFail {
		t.Fatalf("invalidq parse = (%q, authFail=%v)", link, authFail)
	}
}

func TestParseVkey(t *testing.T) {
	body := `{"music.vkey.GetVkey.UrlGetVkey":{"data":{
		"sip":["", "https://sip.example/", "https://second/"],
		"midurlinfo":[{"purl":""},{"purl":"M800mid.mp3?vkey=abc"},{"purl":"other"}]
	}}}`
	if got := ParseVkey(body); got != "https://sip.example/M800mid.mp3?vkey=abc" {
		t.Fatalf("ParseVkey = %q", got)
	}
	noPurl := `{"music.vkey.GetVkey.UrlGetVkey":{"data":{"sip":["https://sip/"],"midurlinfo":[{"purl":""}]}}}`
	if got := ParseVkey(noPurl); got != "" {
		t.Errorf("ParseVkey no purl = %q, want empty", got)
	}
	noSip := `{"music.vkey.GetVkey.UrlGetVkey":{"data":{"sip":[],"midurlinfo":[{"purl":"x"}]}}}`
	if got := ParseVkey(noSip); got != "" {
		t.Errorf("ParseVkey no sip = %q, want empty", got)
	}
	for _, bad := range []string{"bad", `{"music.vkey.GetVkey.UrlGetVkey":{}}`} {
		if got := ParseVkey(bad); got != "" {
			t.Errorf("ParseVkey(%q) = %q, want empty", bad, got)
		}
	}
}

func TestBuildVkeyBody(t *testing.T) {
	body := buildVkeyBody("mid1", "M800mid1.mp3", "Q36")
	root := decodeMapT(t, body)
	commObj := root["comm"].(map[string]any)
	if string(commObj["ct"].(json.Number)) != "19" || commObj["QIMEI36"] != "Q36" {
		t.Errorf("vkey comm mismatch: %#v", commObj)
	}
	mod := root[modVkey+"."+methVkey].(map[string]any)
	if mod["module"] != modVkey || mod["method"] != methVkey {
		t.Errorf("vkey module mismatch: %#v", mod)
	}
	param := mod["param"].(map[string]any)
	if param["guid"] != "1000000000" || param["uin"] != "0" || param["platform"] != "20" ||
		string(param["loginflag"].(json.Number)) != "1" {
		t.Errorf("vkey param mismatch: %#v", param)
	}
	if mid := param["songmid"].([]any); len(mid) != 1 || mid[0] != "mid1" {
		t.Errorf("vkey songmid mismatch: %#v", param["songmid"])
	}
	if fn := param["filename"].([]any); len(fn) != 1 || fn[0] != "M800mid1.mp3" {
		t.Errorf("vkey filename mismatch: %#v", param["filename"])
	}
}

func TestAesB64Vector(t *testing.T) {
	if got := aesB64("hello", "adbcdef123456789"); got != "eCqLEA1y/q2MlV8B/H8XjA==" {
		t.Fatalf("aesB64 vector = %q", got)
	}
	if got := aesB64("x", "short"); got != "" {
		t.Errorf("aesB64 bad key = %q, want empty", got)
	}
}

func TestSignVectors(t *testing.T) {
	if got := makeSign("KEY", "PARAMS", 1760000000, "NONCE", `{"appKey":"0AND0HD6FE4HY80F"}`); got != "56150baff242b7caaa6f4d31a225fef0" {
		t.Errorf("makeSign = %q", got)
	}
	if got := makeHeaderSign(1760000000); got != "9f21d44c3f96c376383c3c4408037e86" {
		t.Errorf("makeHeaderSign = %q", got)
	}
}

func TestRSAPKCS1(t *testing.T) {
	out := rsaPKCS1("hello")
	if len(out) != 256 {
		t.Fatalf("rsaPKCS1 len = %d, want 256", len(out))
	}
	for i := 0; i < len(out); i++ {
		c := out[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Fatalf("rsaPKCS1 non-hex char %q at %d", c, i)
		}
	}
	mod, ok := new(big.Int).SetString(modulusHex, 16)
	if !ok {
		t.Fatal("modulusHex invalid")
	}
	v, ok := new(big.Int).SetString(out, 16)
	if !ok || v.Cmp(mod) >= 0 {
		t.Fatalf("rsaPKCS1 result not in range")
	}
	if out2 := rsaPKCS1("hello"); out2 == out {
		t.Fatalf("rsaPKCS1 padding should be randomized")
	}
	if rsaPKCS1(strings.Repeat("a", 126)) != "" {
		t.Errorf("too-long message should fail")
	}
	if got := rsaPKCS1(strings.Repeat("a", 117)); len(got) != 256 {
		t.Errorf("max-length message should succeed, got len %d", len(got))
	}
}

func TestRandomIMEI(t *testing.T) {
	for n := 0; n < 50; n++ {
		s := randomIMEI()
		if len(s) != 15 {
			t.Fatalf("randomIMEI len = %d: %q", len(s), s)
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				t.Fatalf("randomIMEI non-digit: %q", s)
			}
		}
		sum := 0
		for i := 0; i < 14; i++ {
			d := int(s[i] - '0')
			if i%2 == 0 {
				t := d * 2
				sum += t/10 + t%10
			} else {
				sum += d
			}
		}
		want := byte('0' + (10-sum%10)%10)
		if s[14] != want {
			t.Fatalf("randomIMEI checksum wrong: %q want digit %c", s, want)
		}
	}
}

func TestRandomBeacon(t *testing.T) {
	b := randomBeacon()
	if !strings.HasSuffix(b, ";") {
		t.Fatalf("beacon missing trailing ;: %q", b)
	}
	segs := strings.Split(strings.TrimSuffix(b, ";"), ";")
	if len(segs) != 40 {
		t.Fatalf("beacon segment count = %d, want 40", len(segs))
	}
	if !strings.HasPrefix(segs[0], "k1:2026-10-01") || !strings.HasPrefix(segs[1], "k2:2026-10-01") {
		t.Errorf("beacon k1/k2 mismatch: %q %q", segs[0], segs[1])
	}
	if segs[2] != "k3:0000000000000000" {
		t.Errorf("beacon k3 = %q", segs[2])
	}
	if !strings.HasPrefix(segs[3], "k4:") || len(segs[3]) != 3+16 {
		t.Errorf("beacon k4 = %q", segs[3])
	}
	for i, seg := range segs {
		if !strings.HasPrefix(seg, "k"+strconv.Itoa(i+1)+":") {
			t.Errorf("beacon segment %d = %q", i+1, seg)
		}
	}
}

func TestPayloadJSON(t *testing.T) {
	p := payloadJSON()
	root := decodeMapT(t, p)
	if root["platformId"].(json.Number).String() != "1" ||
		root["appKey"] != appKey ||
		root["appVersion"] != appVersion ||
		root["brand"] != "Xiaomi" ||
		root["model"] != "MI 6" ||
		root["osVersion"] != "Android 10,level 29" ||
		root["packageId"] != "com.tencent.qqmusic" ||
		root["deviceType"] != "Phone" ||
		root["userId"] != "{}" ||
		root["qimei"] != "" || root["qimei36"] != "" {
		t.Errorf("payload fields mismatch: %#v", root)
	}
	androidID, _ := root["androidId"].(string)
	if len(androidID) != 16 {
		t.Errorf("androidId = %q, want 16 hex chars", androidID)
	}
	for i := 0; i < len(androidID); i++ {
		c := androidID[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			t.Errorf("androidId non-hex: %q", androidID)
			break
		}
	}
	imei, _ := root["imei"].(string)
	if len(imei) != 15 {
		t.Errorf("imei = %q, want 15 digits", imei)
	}
	beacon, _ := root["beaconIdSrc"].(string)
	if !strings.HasSuffix(beacon, ";") {
		t.Errorf("beaconIdSrc malformed: %q", beacon)
	}
	reservedStr, _ := root["reserved"].(string)
	if reservedStr == "" {
		t.Fatalf("missing reserved")
	}
	reserved := decodeMapT(t, reservedStr)
	if reserved["manufact"] != "Xiaomi" || reserved["name"] != "MI 6" || reserved["kernel"] != "Linux 5.4.0-54-generic" {
		t.Errorf("reserved mismatch: %#v", reserved)
	}
}

func TestParseQIMEIResponse(t *testing.T) {
	outer := `{"data":"{\"data\":{\"q36\":\"ABC123\"}}"}`
	if got := parseQIMEIResponse(outer); got != "ABC123" {
		t.Errorf("parseQIMEIResponse nested data = %q", got)
	}
	flat := `{"data":"{\"q36\":\"D456\"}"}`
	if got := parseQIMEIResponse(flat); got != "D456" {
		t.Errorf("parseQIMEIResponse flat = %q", got)
	}
	for _, bad := range []string{
		"bad",
		`{}`,
		`{"data":""}`,
		`{"data":{"q36":"x"}}`,
		`{"data":"not json"}`,
	} {
		if got := parseQIMEIResponse(bad); got != "" {
			t.Errorf("parseQIMEIResponse(%q) = %q, want empty", bad, got)
		}
	}
}

func TestParseLyricResponse(t *testing.T) {
	sample := "[ti:测试]\r\n[00:01.00]你好\r\n"
	b64 := base64.StdEncoding.EncodeToString([]byte(sample))
	body := `{"retcode":0,"lyric":"` + b64 + `"}`
	want := bom + "[ti:测试]\n[00:01.00]你好\n"
	if got := ParseLyricResponse(body); got != want {
		t.Fatalf("ParseLyricResponse = %q, want %q", got, want)
	}

	withBOM := bom + "[00:00.00]abc"
	b64bom := base64.StdEncoding.EncodeToString([]byte(withBOM))
	if got := ParseLyricResponse(`{"retcode":0,"lyric":"` + b64bom + `"}`); got != withBOM {
		t.Errorf("already-BOM lyric = %q, want %q", got, withBOM)
	}

	for _, bad := range []string{
		`{"retcode":1101}`,
		`{"retcode":0,"lyric":""}`,
		`{"retcode":0,"lyric":"@@@"}`,
		`{}`,
		`not json`,
	} {
		if got := ParseLyricResponse(bad); got != "" {
			t.Errorf("ParseLyricResponse(%q) = %q, want empty", bad, got)
		}
	}
}

func TestSaveLyricTextOffline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.lrc")
	text := bom + "[00:01.00]hello\r\n"
	n, err := saveLyricText(path, text)
	if err != nil || n != len(text) {
		t.Fatalf("saveLyricText = (%d, %v), want (%d, nil)", n, err, len(text))
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != text {
		t.Fatalf("saved content = %q, %v", string(got), err)
	}

	emptyPath := filepath.Join(dir, "empty.lrc")
	n, err = saveLyricText(emptyPath, "")
	if err != nil || n != 0 {
		t.Fatalf("saveLyricText empty = (%d, %v)", n, err)
	}
	if _, err := os.Stat(emptyPath); !os.IsNotExist(err) {
		t.Fatalf("empty lyric should not create file: %v", err)
	}

	badPath := filepath.Join(dir, "missing", "x.lrc")
	if n, err := saveLyricText(badPath, "x"); err == nil || n != 0 {
		t.Fatalf("saveLyricText bad path = (%d, %v), want error", n, err)
	}
}

func TestFetchAndSaveLyricEmptyIDOffline(t *testing.T) {
	if got := FetchLyric(""); got != "" {
		t.Errorf("FetchLyric empty = %q", got)
	}
	if got := FetchLyric("#F000"); got != "" {
		t.Errorf("FetchLyric empty mid = %q", got)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "x.lrc")
	n, err := SaveLyric("", p)
	if err != nil || n != 0 {
		t.Fatalf("SaveLyric empty id = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file should not exist after empty id save: %v", err)
	}
}
