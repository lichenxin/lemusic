package netease

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichenxin/lemusic/internal/model"
)

const (
	plain       = `{"a":1}`
	goldAES1    = "U7nqija8yGUt9t6SPGXNjQ=="
	goldParams  = "YAwRl+G2bY1p+OPVaNP5X8s9Uhpi3XTuYj7MQLpJqic="
	goldEscaped = "params=YAwRl%2BG2bY1p%2BOPVaNP5X8s9Uhpi3XTuYj7MQLpJqic%3D&encSecKey="
	goldEncSec  = "140045a002b91307e676d6ffa2aeb6db1ebf4fb93efbb4b5bcb4130cbbf58f0492d8beae356e0797f638618aff2b6874c4cc55ccc3c150c63d7acb1f3219533599ff220fe2c0c8d2e0fc04e3d8b0a1734028169acee3d66f14eb41453b746236c6ed368f7de91ab749474d540f5744497849353f7dc2c05d4461fdb9b5de86d2"
)

func TestReverse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"abc", "cba"},
		{"", ""},
		{"ab", "ba"},
		{"晴天", "天晴"},
	}
	for _, c := range cases {
		if got := Reverse(c.in); got != c.want {
			t.Errorf("Reverse(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestWeapiCryptoGoldVectors(t *testing.T) {
	if got := AESOnce(plain, "0CoJUm6Qyw8W8jud"); got != goldAES1 {
		t.Errorf("AESOnce = %q, want %q", got, goldAES1)
	}

	if got := WeapiParams(plain); got != goldParams {
		t.Errorf("WeapiParams = %q, want %q", got, goldParams)
	}

	es := RSAEncrypt(SecretKey())
	if es != goldEncSec {
		t.Errorf("RSAEncrypt(SecretKey()) = %q, want %q", es, goldEncSec)
	}
	if len(es) != 256 {
		t.Errorf("encSecKey len = %d, want 256", len(es))
	}

	if got := WeapiBody(plain); got != goldEscaped+goldEncSec {
		t.Errorf("WeapiBody = %q, want %q", got, goldEscaped+goldEncSec)
	}

	a := WeapiParams(`{"s":"晴天"}`)
	b := WeapiParams(`{"s":"晴天"}`)
	if a != b {
		t.Errorf("WeapiParams not deterministic: %q vs %q", a, b)
	}
}

func TestUrlsafeB64(t *testing.T) {
	if got := urlsafeB64("a+b/c="); got != "a%2Bb%2Fc%3D" {
		t.Errorf("urlsafeB64 = %q", got)
	}
}

func esc(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "|"), "\n", "|")
}

func TestMergeTranslation(t *testing.T) {
	cases := []struct {
		name   string
		lrc    string
		tlyric string
		want   string
	}{
		{
			name:   "译文并进原文（两行都并）",
			lrc:    "[00:12.34]原文一\n[00:20.00]原文二\n",
			tlyric: "[00:12.34]译文一\n[00:20.00]译文二\n",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n[00:20.00]译文二\r\n",
		},
		{
			name:   "译文缺一行 ⇒ 只并那一行",
			lrc:    "[00:12.34]原文一\n[00:20.00]原文二\n",
			tlyric: "[00:12.34]译文一\n",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n",
		},
		{
			name:   "无译文 ⇒ 原文原样",
			lrc:    "[00:12.34]原文一\n[00:20.00]原文二\n",
			tlyric: "",
			want:   "[00:12.34]原文一\n[00:20.00]原文二\n",
		},
		{
			name:   "元信息行跳过（两边都不认）",
			lrc:    "[ti:歌名]\n[00:12.34]原文一\n",
			tlyric: "[00:12.34]译文一\n[ar:歌手]\n译文垃圾\n",
			want:   "[ti:歌名]\r\n[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
		{
			name:   "行首空格 + 标签",
			lrc:    "[00:12.34]原文一\n",
			tlyric: "  [00:12.34]译文一\n",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
		{
			name:   "标签后无文字 ⇒ 不算译文",
			lrc:    "[00:12.34]原文一\n[00:20.00]原文二\n",
			tlyric: "[00:12.34]\n",
			want:   "[00:12.34]原文一\r\n[00:20.00]原文二\r\n",
		},
		{
			name:   "非法时间形状不认",
			lrc:    "[00:09]好的\n",
			tlyric: "[01:xx]乱码\n[12]乱码\n",
			want:   "[00:09]好的\r\n",
		},
		{
			name:   "空行不炸、末尾不多空行",
			lrc:    "\n[00:12.34]原文一\n\n",
			tlyric: "\n[00:12.34]译文一\n\n",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MergeTranslation(c.lrc, c.tlyric)
			if esc(got) != esc(c.want) {
				t.Errorf("got  = %q", esc(got))
				t.Errorf("want = %q", esc(c.want))
			}
		})
	}

	merged := MergeTranslation("[00:12.34]原文一\n", "[00:12.34]译文一\n")
	if strings.Contains(strings.ReplaceAll(merged, "\r\n", ""), "\n") {
		t.Errorf("merged lyrics contain bare LF: %q", merged)
	}
}

func TestComposeLrcModes(t *testing.T) {
	lrc := "[00:12.34]原文一\n[00:20.00]原文二\n"
	tlyric := "[00:12.34]译文一\n[00:20.00]译文二\n"

	cases := []struct {
		name   string
		lrc    string
		tlyric string
		mode   string
		want   string
	}{
		{
			name:   "both 并译文",
			lrc:    lrc,
			tlyric: tlyric,
			mode:   "both",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n[00:20.00]译文二\r\n",
		},
		{
			name:   "orig 只要原文",
			lrc:    lrc,
			tlyric: tlyric,
			mode:   "orig",
			want:   "[00:12.34]原文一\r\n[00:20.00]原文二\r\n",
		},
		{
			name:   "trans 只要译文",
			lrc:    lrc,
			tlyric: tlyric,
			mode:   "trans",
			want:   "[00:12.34]译文一\r\n[00:20.00]译文二\r\n",
		},
		{
			name:   "trans 但没有译文 ⇒ 退回原文",
			lrc:    lrc,
			tlyric: "",
			mode:   "trans",
			want:   "[00:12.34]原文一\r\n[00:20.00]原文二\r\n",
		},
		{
			name:   "orig 没有译文",
			lrc:    lrc,
			tlyric: "",
			mode:   "orig",
			want:   "[00:12.34]原文一\r\n[00:20.00]原文二\r\n",
		},
		{
			name:   "空原文 ⇒ 空",
			lrc:    "",
			tlyric: tlyric,
			mode:   "both",
			want:   "",
		},
		{
			name:   "未知 mode 按 both",
			lrc:    lrc,
			tlyric: tlyric,
			mode:   "",
			want:   "[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n[00:20.00]译文二\r\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ComposeLrc(c.lrc, c.tlyric, c.mode); got != c.want {
				t.Errorf("got  = %q", got)
				t.Errorf("want = %q", c.want)
			}
		})
	}
}

func TestUserAgentHeadersAndFmtSize(t *testing.T) {
	ua := UserAgent()
	if !strings.Contains(ua, "Chrome/134.0.0.0") || !strings.HasPrefix(ua, "Mozilla/5.0") {
		t.Errorf("UserAgent = %q", ua)
	}
	h := Headers()
	if len(h) != 2 {
		t.Errorf("Headers len = %d, want 2 (%#v)", len(h), h)
	}
	if h["Referer"] != "https://music.163.com/" {
		t.Errorf("Referer = %q", h["Referer"])
	}
	if h["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Errorf("Content-Type = %q", h["Content-Type"])
	}

	sizeCases := []struct {
		n    int
		want string
	}{
		{-1, ""},
		{0, ""},
		{512, "0 KB"},
		{1024, "1 KB"},
		{1536, "1 KB"},
		{2048, "2 KB"},
		{1572864, "1.50 MB"},
		{45759856, "43.63 MB"},
		{1610612736, "1.50 GB"},
	}
	for _, c := range sizeCases {
		if got := FmtSize(c.n); got != c.want {
			t.Errorf("FmtSize(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestSearchAndURLPayloads(t *testing.T) {
	if got, want := searchPayload("周杰伦 晴天", 10), `{"s":"周杰伦 晴天","type":"1","limit":"10","offset":"0"}`; got != want {
		t.Errorf("searchPayload = %q, want %q", got, want)
	}
	if got, want := searchPayload("a\"b\nc", 5), `{"s":"a\"b\nc","type":"1","limit":"5","offset":"0"}`; got != want {
		t.Errorf("searchPayload escape = %q, want %q", got, want)
	}
	if got, want := urlPayload([]string{"1", "2"}), `{"ids":"[1,2]","level":"exhigh","encodeType":"mp3"}`; got != want {
		t.Errorf("urlPayload = %q, want %q", got, want)
	}
	if got, want := urlPayload([]string{"123"}), `{"ids":"[123]","level":"exhigh","encodeType":"mp3"}`; got != want {
		t.Errorf("urlPayload single = %q, want %q", got, want)
	}
}

func TestParseSearchResponse(t *testing.T) {
	body := `{
		"code": 200,
		"result": {
			"songs": [
				{"id": 1001, "name": "晴天", "artists": [{"name": "周杰伦"}, {"name": "温岚"}],
				 "album": {"name": "叶惠美"}, "duration": 269500},
				{"id": 1002, "name": "青衣", "ar": [null, {"name": "某人"}],
				 "al": {"name": "专辑"}, "dt": 200999},
				{"id": 0, "name": "零 ID"},
				{"name": "没有 ID"},
				"not an object",
				{"id": 1003, "name": "", "artists": [], "album": null, "duration": 0}
			]
		}
	}`

	rows := parseSearchResponse(body)
	if len(rows) != 3 {
		t.Fatalf("parseSearchResponse len = %d, want 3: %#v", len(rows), rows)
	}

	r0 := rows[0]
	if r0.ID != "1001" || r0.Name != "晴天" || r0.Artist != "周杰伦/温岚" || r0.Album != "叶惠美" {
		t.Errorf("row0 basic fields wrong: %#v", r0)
	}
	if r0.Duration != "269" || r0.Ext != "" || r0.SizeText != "" || r0.Bytes != 0 {
		t.Errorf("row0 size/duration wrong: %#v", r0)
	}
	if r0.Src != "netease" || r0.URL != "" {
		t.Errorf("row0 src/url wrong: %#v", r0)
	}

	r1 := rows[1]
	if r1.ID != "1002" || r1.Artist != "某人" || r1.Album != "专辑" || r1.Duration != "200" {
		t.Errorf("row1 fields wrong: %#v", r1)
	}

	r2 := rows[2]
	if r2.ID != "1003" || r2.Name != "" || r2.Artist != "" || r2.Album != "" || r2.Duration != "0" {
		t.Errorf("row2 empty fields wrong: %#v", r2)
	}

	if got := parseSearchResponse(`{"code":50000005,"result":{"songs":[{"id":1}]}}`); len(got) != 0 {
		t.Errorf("non-200 code -> %#v, want empty", got)
	}
	if got := parseSearchResponse("not json"); len(got) != 0 {
		t.Errorf("invalid json -> %#v, want empty", got)
	}
	if got := parseSearchResponse(`{"code":200}`); len(got) != 0 {
		t.Errorf("missing result -> %#v, want empty", got)
	}
	if got := parseSearchResponse(`{"code":200,"result":{"songs":{}}}`); len(got) != 0 {
		t.Errorf("songs non-array -> %#v, want empty", got)
	}
}

func TestParseBatchSizes(t *testing.T) {
	body := `{
		"code": 200,
		"data": [
			{"id": 1001, "size": 12345},
			{"id": "1002", "size": 999},
			{"id": 1003, "size": 0},
			{"id": 1004, "size": -5},
			{"id": 0, "size": 77},
			"bad"
		]
	}`
	sizes := parseBatchSizes(body)
	if len(sizes) != 2 {
		t.Fatalf("parseBatchSizes len = %d, want 2: %#v", len(sizes), sizes)
	}
	if sizes["1001"] != 12345 || sizes["1002"] != 999 {
		t.Errorf("parseBatchSizes = %#v", sizes)
	}
	if got := parseBatchSizes(`{"data":{}}`); len(got) != 0 {
		t.Errorf("data non-array -> %#v, want empty", got)
	}
	if got := parseBatchSizes("not json"); len(got) != 0 {
		t.Errorf("invalid json -> %#v, want empty", got)
	}
}

func TestParseBatchEntries(t *testing.T) {
	body := `{
		"data": [
			{"id": 1001, "url": "https://x/a.mp3", "size": 123},
			{"id": 1002, "url": null, "size": 456},
			{"id": 1003, "url": "https://x/b.flac", "size": 0},
			{"id": 1004, "url": "None", "size": 789},
			{"id": 0, "url": "https://x/c.mp3", "size": 10}
		]
	}`
	e := parseBatchEntries(body)
	if len(e) != 4 {
		t.Fatalf("parseBatchEntries len = %d, want 4: %#v", len(e), e)
	}
	if e["1001"].URL != "https://x/a.mp3" || e["1001"].Size != 123 {
		t.Errorf("1001 = %+v", e["1001"])
	}
	if e["1002"].URL != "" || e["1002"].Size != 456 {
		t.Errorf("1002 = %+v", e["1002"])
	}
	if e["1003"].URL != "https://x/b.flac" || e["1003"].Size != 0 {
		t.Errorf("1003 = %+v", e["1003"])
	}
	if e["1004"].URL != "" || e["1004"].Size != 789 {
		t.Errorf("1004 = %+v", e["1004"])
	}
	if _, ok := e["0"]; ok {
		t.Error("id 0 should be skipped")
	}
}

func TestParseDirectURL(t *testing.T) {
	body := `{
		"code": 200,
		"data": [
			{"id": 2, "url": "https://x/b.mp3"},
			{"id": 1, "url": "https://x/a.flac"},
			{"id": 3, "url": null}
		]
	}`
	cases := []struct {
		id   string
		want string
	}{
		{"1", "https://x/a.flac"},
		{"2", "https://x/b.mp3"},
		{"3", ""},
		{"4", ""},
	}
	for _, c := range cases {
		if got := parseDirectURL(body, c.id); got != c.want {
			t.Errorf("parseDirectURL(%q) = %q, want %q", c.id, got, c.want)
		}
	}
	if got := parseDirectURL("not json", "1"); got != "" {
		t.Errorf("invalid json -> %q, want empty", got)
	}
	if got := parseDirectURL(`{"data":{}}`, "1"); got != "" {
		t.Errorf("data non-array -> %q, want empty", got)
	}
}

func TestProbeRowOfflineCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	row := &model.SongRow{
		ID:       "2668397359",
		Ext:      "mp3",
		SizeText: "1 KB",
		Bytes:    1024,
		URL:      "",
	}
	before := *row
	ProbeRow(ctx, row)
	if *row != before {
		t.Errorf("ProbeRow with canceled ctx changed row: got %#v, want %#v", *row, before)
	}
	ProbeRow(ctx, nil)
}

func TestLyricPayloadAndHelpers(t *testing.T) {
	if got, want := lyricPayload("123"), `{"id":"123","lv":"-1","kv":"-1","tv":"-1","csrf_token":""}`; got != want {
		t.Errorf("lyricPayload = %q, want %q", got, want)
	}

	tagCases := []struct {
		line string
		want string
	}{
		{"[00:12.34]原文", "[00:12.34]"},
		{"  \t[00:12.34]原文", "[00:12.34]"},
		{"[ti:歌名]", ""},
		{"[ar:歌手]", ""},
		{"[01:xx]乱码", ""},
		{"[12]乱码", ""},
		{"no tag", ""},
		{"[00:12.34", ""},
		{"", ""},
	}
	for _, c := range tagCases {
		if got := tagOf(c.line); got != c.want {
			t.Errorf("tagOf(%q) = %q, want %q", c.line, got, c.want)
		}
	}

	afterCases := []struct {
		line, tag, want string
	}{
		{"[00:12.34]你好", "[00:12.34]", "你好"},
		{"  [00:12.34]你好", "[00:12.34]", "你好"},
		{"[00:12.34]", "[00:12.34]", ""},
		{"abc", "[00:12.34]", ""},
		{"[00:12.34]x", "", ""},
	}
	for _, c := range afterCases {
		if got := afterTag(c.line, c.tag); got != c.want {
			t.Errorf("afterTag(%q, %q) = %q, want %q", c.line, c.tag, got, c.want)
		}
	}
}

func TestParseLyricResponse(t *testing.T) {
	body := `{
		"code": 200,
		"lrc": {"version": 1, "lyric": "[00:12.34]原文一\n"},
		"tlyric": {"version": 1, "lyric": "[00:12.34]译文一\n"}
	}`
	lrc, tly, ok := parseLyricResponse(body)
	if !ok || lrc != "[00:12.34]原文一\n" || tly != "[00:12.34]译文一\n" {
		t.Errorf("parseLyricResponse valid = (%q, %q, %v)", lrc, tly, ok)
	}

	lrc, tly, ok = parseLyricResponse(`{"code":200,"lrc":{"lyric":"[00:12.34]原文一"}}`)
	if !ok || lrc != "[00:12.34]原文一" || tly != "" {
		t.Errorf("parseLyricResponse no tlyric = (%q, %q, %v)", lrc, tly, ok)
	}

	lrc, tly, ok = parseLyricResponse(`{"code":200,"lrc":{"lyric":"a"},"tlyric":null}`)
	if !ok || lrc != "a" || tly != "" {
		t.Errorf("parseLyricResponse null tlyric = (%q, %q, %v)", lrc, tly, ok)
	}

	if _, _, ok = parseLyricResponse(`{"code":404}`); ok {
		t.Error("parseLyricResponse non-200 should not be ok")
	}
	if _, _, ok = parseLyricResponse("not json"); ok {
		t.Error("parseLyricResponse invalid json should not be ok")
	}
}

func TestFetchLyricAndSaveEmptyIDOffline(t *testing.T) {
	if got := FetchLyric(""); got != "" {
		t.Errorf("FetchLyric empty = %q", got)
	}
	if got := FetchLyricMode("", "orig"); got != "" {
		t.Errorf("FetchLyricMode empty = %q", got)
	}

	dir := t.TempDir()
	p := filepath.Join(dir, "x.lrc")
	n, err := SaveLyric("", p)
	if err != nil || n != 0 {
		t.Fatalf("SaveLyric empty id = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file should not exist after empty id SaveLyric: %v", err)
	}
	n, err = SaveLyricMode("", p, "trans")
	if err != nil || n != 0 {
		t.Fatalf("SaveLyricMode empty id = (%d, %v), want (0, nil)", n, err)
	}
}

func TestWriteLyricText(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.lrc")
	text := "\uFEFF[00:01.00]你好\r\n"
	n, err := writeLyricText(text, p)
	if err != nil {
		t.Fatalf("writeLyricText error: %v", err)
	}
	if n != len([]byte(text)) {
		t.Errorf("writeLyricText bytes = %d, want %d", n, len([]byte(text)))
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if string(raw) != text {
		t.Errorf("written content = %q, want %q", string(raw), text)
	}

	p2 := filepath.Join(dir, "empty.lrc")
	n, err = writeLyricText("", p2)
	if err != nil || n != 0 {
		t.Errorf("writeLyricText empty = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := os.Stat(p2); !os.IsNotExist(err) {
		t.Errorf("empty text should not create file: %v", err)
	}

	n, err = writeLyricText("x", filepath.Join(dir, "missing", "a.lrc"))
	if err == nil || n != 0 {
		t.Errorf("writeLyricText bad path = (%d, %v), want (0, error)", n, err)
	}
}
