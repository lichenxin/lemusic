package kugou

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichenxin/lemusic/internal/model"
)

func TestUserAgentAndHeaders(t *testing.T) {
	if !strings.Contains(UserAgent(), "Chrome/134.0.0.0") {
		t.Fatalf("unexpected UA: %q", UserAgent())
	}
	h := Headers()
	if h == nil || len(h) != 0 {
		t.Fatalf("headers = %#v, want empty map", h)
	}
	h["X-Test"] = "1"
	if len(Headers()) != 0 {
		t.Fatal("Headers should return a fresh map")
	}
}

func TestFmtSize(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{-5, ""},
		{0, ""},
		{512, "0 KB"},
		{1023, "0 KB"},
		{1024, "1 KB"},
		{1536, "1 KB"},
		{1048575, "1023 KB"},
		{1048576, "1.00 MB"},
		{16560066, "15.79 MB"},
		{34671893, "33.06 MB"},
		{1073741824, "1.00 GB"},
		{1610612736, "1.50 GB"},
	}
	for _, c := range cases {
		if got := FmtSize(c.n); got != c.want {
			t.Errorf("FmtSize(%d) = %q, want %q", c.n, got, c.want)
		}
		if got, want := FmtSize(c.n), model.FmtSize(c.n); got != want {
			t.Errorf("FmtSize(%d) = %q, model.FmtSize = %q", c.n, got, want)
		}
	}
}

func TestSearchURL(t *testing.T) {
	raw := SearchURL("周杰伦 晴天", 20)
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse search url: %v", err)
	}
	if u.Scheme != "https" || u.Host != "mobilecdn.kugou.com" || u.Path != "/api/v3/search/song" {
		t.Fatalf("unexpected search url base: %s", raw)
	}
	q := u.Query()
	want := map[string]string{
		"format":   "json",
		"keyword":  "周杰伦 晴天",
		"page":     "1",
		"pagesize": "20",
		"showtype": "1",
	}
	for k, v := range want {
		if got := q.Get(k); got != v {
			t.Errorf("query %s = %q, want %q", k, got, v)
		}
	}
	if len(q) != len(want) {
		t.Errorf("query key count = %d, want %d (%v)", len(q), len(want), q)
	}
}

func TestWebSearchURL(t *testing.T) {
	raw := WebSearchURL("晴天", 15)
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse web search url: %v", err)
	}
	if u.Scheme != "https" || u.Host != "songsearch.kugou.com" || u.Path != "/song_search_v2" {
		t.Fatalf("unexpected web search url base: %s", raw)
	}
	q := u.Query()
	want := map[string]string{
		"format":   "json",
		"keyword":  "晴天",
		"platform": "WebFilter",
		"page":     "1",
		"pagesize": "15",
	}
	for k, v := range want {
		if got := q.Get(k); got != v {
			t.Errorf("query %s = %q, want %q", k, got, v)
		}
	}
	if len(q) != len(want) {
		t.Errorf("query key count = %d, want %d (%v)", len(q), len(want), q)
	}
}

func TestCDNKeyAndURL(t *testing.T) {
	const h128 = "b3a52a7a958bf0aed0ebfba2e9a818b7"
	const hflac = "857879479e698d729640a5716dc3e56f"
	if got, want := CDNKey(h128), "424f29553d15bf73b64402eda7c4f7e4"; got != want {
		t.Errorf("CDNKey(128) = %q, want %q", got, want)
	}
	if got, want := CDNKey(hflac), "ced4966efac362219f9d884dfe8303ec"; got != want {
		t.Errorf("CDNKey(flac) = %q, want %q", got, want)
	}
	if CDNKey("B3A52A7A958BF0AED0EBFBA2E9A818B7") == "424f29553d15bf73b64402eda7c4f7e4" {
		t.Error("uppercase hash should produce a different key")
	}
	wantURL := "https://trackercdn.kugou.com/i/v2/?cdnBackup=1&behavior=download&pid=1&cmd=21&appid=1001" +
		"&hash=b3a52a7a958bf0aed0ebfba2e9a818b7&key=424f29553d15bf73b64402eda7c4f7e4"
	if got := CDNURL(h128); got != wantURL {
		t.Errorf("CDNURL = %q, want %q", got, wantURL)
	}
	if !strings.HasPrefix(CDNURL("abc"), "https://") {
		t.Error("CDNURL should be https")
	}
	if !strings.Contains(CDNURL("abc"), "hash=abc") || !strings.Contains(CDNURL("abc"), "&key=") {
		t.Error("CDNURL should contain hash and key")
	}
}

func webBody() string {
	b := `{"status":1,"data":{"total":3,"lists":[`
	b += `{"FileHash":"D127128A450B602A12A51472BA5C4ED8","FileSize":2825069,"SongName":"晴天 (深情版)",`
	b += `"SQFileHash":"","SQFileSize":0,"ResFileHash":"","ResFileSize":0,"ResBitrate":0},`
	b += `{"FileHash":"AB41143D00432376AC8A90EA3DD6A500","FileSize":5211634,"SongName":"晴天 (深情版)",`
	b += `"HQFileHash":"881A67C52BD1900A380976A14EA3B5E1","HQFileSize":8243410,`
	b += `"SQFileHash":"81D426F2F5223FEB7EB8CED8C153876B","SQFileSize":16560066,"SQBitrate":642,`
	b += `"ResFileHash":"E59A56FC7874A884DD07ECA356A8DF65","ResFileSize":34671893,"ResBitrate":1346},`
	b += `{"FileHash":"822aede5d9e6d0ce4750284e638621f3","FileSize":2390770,`
	b += `"ResFileHash":"e2f3168adad4c6b1e56e313eb9000d01","ResFileSize":4376302,"ResBitrate":585}`
	b += `]}}`
	return b
}

func okRow() model.SongRow {
	return model.SongRow{
		ID:       "ab41143d00432376ac8a90ea3dd6a500",
		Name:     "晴天 (深情版)",
		Artist:   "肖启伦",
		Album:    "专辑",
		Duration: "206",
		Ext:      "flac",
		SizeText: "15.79 MB",
		Bytes:    16560066,
		Src:      "kugou",
		URL:      "http://old-sq-link",
	}
}

func TestParseWebRes(t *testing.T) {
	m := ParseWebRes(webBody())
	if len(m) != 4 {
		t.Fatalf("map len = %d, want 4: %#v", len(m), m)
	}
	a, ok := m["AB41143D00432376AC8A90EA3DD6A500"]
	if !ok || a == nil {
		t.Fatal("FileHash (128 tier) should hit")
	}
	if a[0] != "E59A56FC7874A884DD07ECA356A8DF65" || a[1] != "34671893" || a[2] != "1346" {
		t.Errorf("res tuple = %#v", a)
	}
	viaSQ := m["81D426F2F5223FEB7EB8CED8C153876B"]
	if viaSQ == nil || viaSQ[0] != "E59A56FC7874A884DD07ECA356A8DF65" {
		t.Errorf("SQ hash lookup = %#v", viaSQ)
	}
	if viaHQ := m["881A67C52BD1900A380976A14EA3B5E1"]; viaHQ == nil || viaHQ[0] != a[0] {
		t.Errorf("HQ hash lookup = %#v", viaHQ)
	}
	c := m["822AEDE5D9E6D0CE4750284E638621F3"]
	if c == nil {
		t.Fatal("lowercase FileHash should be keyed uppercase")
	}
	if c[0] != "E2F3168ADAD4C6B1E56E313EB9000D01" {
		t.Errorf("lowercase ResFileHash = %q, want uppercase", c[0])
	}
	if _, exists := m["D127128A450B602A12A51472BA5C4ED8"]; exists {
		t.Error("entry without Res should not be in map")
	}

	for _, body := range []string{"{}", "<html>502</html>", "", `{"data":{"total":0}}`, `{"data":{"lists":"x"}}`, `{"data":{"lists":[1,{"FileHash":"x","ResFileHash":"y","ResFileSize":0}]}}`} {
		if got := ParseWebRes(body); len(got) != 0 {
			t.Errorf("ParseWebRes(%q) len = %d, want 0 (%#v)", body, len(got), got)
		}
	}
}

func TestMergeWeb(t *testing.T) {
	webmap := ParseWebRes(webBody())

	rows := []model.SongRow{okRow()}
	MergeWeb(rows, webmap)
	r0 := rows[0]
	if r0.ID != "E59A56FC7874A884DD07ECA356A8DF65" {
		t.Errorf("id = %q", r0.ID)
	}
	if r0.Ext != "flac" {
		t.Errorf("ext = %q, want flac", r0.Ext)
	}
	if r0.Bytes != 34671893 {
		t.Errorf("bytes = %d, want 34671893", r0.Bytes)
	}
	if r0.SizeText != FmtSize(34671893) {
		t.Errorf("size text = %q, want %q", r0.SizeText, FmtSize(34671893))
	}
	if r0.URL != "" {
		t.Errorf("old direct link should be cleared, got %q", r0.URL)
	}

	sqrow := model.SongRow{
		ID:       "81d426f2f5223feb7eb8ced8c153876b",
		Name:     "晴天 (深情版)",
		Artist:   "肖启伦",
		Album:    "专辑",
		Duration: "206",
		Ext:      "flac",
		SizeText: "15.79 MB",
		Bytes:    16560066,
		Src:      "kugou",
	}
	rowsSq := []model.SongRow{sqrow}
	MergeWeb(rowsSq, webmap)
	if rowsSq[0].ID != "E59A56FC7874A884DD07ECA356A8DF65" || rowsSq[0].Bytes != 34671893 {
		t.Errorf("SQ row not upgraded: %#v", rowsSq[0])
	}

	paid := model.SongRow{ID: "AB41143D00432376AC8A90EA3DD6A500", Name: "x", Artist: "y", Album: "z", Duration: "0", Src: "kugou"}
	rows2 := []model.SongRow{paid}
	MergeWeb(rows2, webmap)
	if rows2[0].ID != paid.ID || rows2[0].Ext != "" {
		t.Errorf("paid row should stay unchanged: %#v", rows2[0])
	}

	small := model.SongRow{
		ID: "822aede5d9e6d0ce4750284e638621f3", Name: "x", Artist: "y", Album: "z",
		Duration: "59", Ext: "flac", SizeText: "10.00 MB", Bytes: 10485760, Src: "kugou",
	}
	rows3 := []model.SongRow{small}
	MergeWeb(rows3, webmap)
	if rows3[0].ID != small.ID || rows3[0].Bytes != 10485760 {
		t.Errorf("smaller res should not downgrade row: %#v", rows3[0])
	}

	other := model.SongRow{
		ID: "ffffffffffffffffffffffffffffffff", Name: "x", Artist: "y", Album: "z",
		Duration: "100", Ext: "flac", SizeText: "5.00 MB", Bytes: 5242880, Src: "kugou",
	}
	rows4 := []model.SongRow{other}
	MergeWeb(rows4, webmap)
	if rows4[0].ID != other.ID {
		t.Errorf("missing map entry should leave row unchanged: %#v", rows4[0])
	}

	rows5 := []model.SongRow{okRow()}
	MergeWeb(rows5, map[string][]string{})
	if rows5[0].ID != "ab41143d00432376ac8a90ea3dd6a500" {
		t.Errorf("empty map should leave row unchanged: %#v", rows5[0])
	}

	mp3Row := model.SongRow{
		ID: "H128", Name: "x", Artist: "y", Album: "z",
		Duration: "100", Ext: "mp3", SizeText: "5.00 MB", Bytes: 5242880, Src: "kugou",
	}
	rows6 := []model.SongRow{mp3Row}
	MergeWeb(rows6, map[string][]string{"H128": {"RES320", "6000000", "320"}})
	if rows6[0].ID != "RES320" || rows6[0].Ext != "mp3" || rows6[0].Bytes != 6000000 {
		t.Errorf("low-bitrate res should be labeled mp3: %#v", rows6[0])
	}
}

func TestParseSearchRows(t *testing.T) {
	body := `{
		"data": {"info": [
			{"hash":"h128a","songname":"晴天","singername":"A","album_name":"专辑A","duration":206,
			 "sqhash":"sqhash1","sqfilesize":16560066,"pay_type_sq":0,"price_sq":0,"sqprivilege":0,
			 "320hash":"h320a","320filesize":8243410,"pay_type_320":0,"price_320":0,"320privilege":0,
			 "filesize":2825069,"pay_type":0,"price":0,"privilege":0},
			{"hash":"h128b","songname":"付费SQ","singername":"B","album_name":"专辑B","duration":100,
			 "sqhash":"sqhash2","sqfilesize":1000,"pay_type_sq":1,"price_sq":0,"sqprivilege":0,
			 "320hash":"h320b","320filesize":8243410,"pay_type_320":0,"price_320":0,"320privilege":0},
			{"hash":"h128c","songname":"128档","singername":"C","album_name":"","duration":"59",
			 "sqhash":"sqhash3","sqfilesize":0,"pay_type_sq":0,"price_sq":0,"sqprivilege":0,
			 "320hash":"h320c","320filesize":8243410,"pay_type_320":0,"price_320":2,"320privilege":0,
			 "filesize":2825069,"pay_type":0,"price":0,"privilege":0},
			{"hash":"paidhash","songname":"付费","singername":"D","album_name":"专辑D","duration":10,
			 "sqhash":"sqpaid","sqfilesize":100,"pay_type_sq":1,"price_sq":0,"sqprivilege":0,
			 "320hash":"h320paid","320filesize":100,"pay_type_320":0,"price_320":0,"320privilege":1,
			 "filesize":100,"pay_type":0,"price":0,"privilege":1},
			{"hash":"","songname":"无 hash"},
			"not an object"
		]}}
	`
	rows := parseSearchRows(body)
	if len(rows) != 4 {
		t.Fatalf("rows len = %d, want 4: %#v", len(rows), rows)
	}

	r0 := rows[0]
	if r0.ID != "sqhash1" || r0.Ext != "flac" || r0.Bytes != 16560066 || r0.SizeText != FmtSize(16560066) {
		t.Errorf("row0 = %#v", r0)
	}
	if r0.Name != "晴天" || r0.Artist != "A" || r0.Album != "专辑A" || r0.Duration != "206" || r0.Src != "kugou" || r0.URL != "" {
		t.Errorf("row0 fields = %#v", r0)
	}

	r1 := rows[1]
	if r1.ID != "h320b" || r1.Ext != "mp3" || r1.Bytes != 8243410 || r1.SizeText != FmtSize(8243410) {
		t.Errorf("row1 = %#v", r1)
	}

	r2 := rows[2]
	if r2.ID != "h128c" || r2.Ext != "mp3" || r2.Bytes != 2825069 || r2.SizeText != FmtSize(2825069) {
		t.Errorf("row2 = %#v", r2)
	}

	r3 := rows[3]
	if r3.ID != "paidhash" || r3.Ext != "" || r3.Bytes != 0 || r3.SizeText != "" {
		t.Errorf("paid row3 = %#v", r3)
	}

	for _, body := range []string{"", "not json", "{}", `{"data":{}}`, `{"data":{"info":"x"}}`} {
		if got := parseSearchRows(body); len(got) != 0 {
			t.Errorf("parseSearchRows(%q) len = %d, want 0", body, len(got))
		}
	}
}

func TestParseDirectURL(t *testing.T) {
	body := `{"status":1,"mp3Url":["","http://a/1.mp3","http://b/2.mp3"]}`
	if got := parseDirectURL(body); got != "http://a/1.mp3" {
		t.Errorf("parseDirectURL = %q", got)
	}
	if got := parseDirectURL(`{"status":2,"mp3Url":["http://a/1.mp3"]}`); got != "" {
		t.Errorf("status=2 should be empty, got %q", got)
	}
	if got := parseDirectURL(`{"status":1}`); got != "" {
		t.Errorf("missing mp3Url should be empty, got %q", got)
	}
	if got := parseDirectURL(`{"status":1,"mp3Url":"http://a/1.mp3"}`); got != "" {
		t.Errorf("non-array mp3Url should be empty, got %q", got)
	}
	if got := parseDirectURL("not json"); got != "" {
		t.Errorf("invalid json should be empty, got %q", got)
	}
}

func TestLyricHelpersOffline(t *testing.T) {
	if got := FetchLyric("", "晴天", "周杰伦", "269"); got != "" {
		t.Errorf("FetchLyric empty hash = %q, want empty", got)
	}
	if got := decodeLyricContent(""); got != "" {
		t.Errorf("empty base64 = %q", got)
	}
	if got := decodeLyricContent("@@@"); got != "" {
		t.Errorf("bad base64 = %q", got)
	}
	short := "5peg5q2M5q2M"
	if got := decodeLyricContent(short); got != "" {
		t.Errorf("short placeholder should be empty, got %q", got)
	}
	lrc := "[ti:晴天]\r\n[00:00.00]故事的小黄花\r\n"
	b64 := "W3RpOuaZtOWkqV0NClswMDowMC4wMF3mlYXkuovnmoTlsI/pu4ToirENCg=="
	if got := decodeLyricContent(b64); got != lrc {
		t.Errorf("decodeLyricContent = %q, want %q", got, lrc)
	}
	lid, akey := lyricCandidate(`{"candidates":[{"id":123,"accesskey":"abc"}]}`)
	if lid != "123" || akey != "abc" {
		t.Errorf("lyricCandidate = (%q, %q), want (123, abc)", lid, akey)
	}
	if lid, akey := lyricCandidate(`{"candidates":[null,{"id":7,"accesskey":"k"}]}`); lid != "7" || akey != "k" {
		t.Errorf("lyricCandidate skip null = (%q, %q)", lid, akey)
	}
	if lid, akey := lyricCandidate("{}"); lid != "" || akey != "" {
		t.Errorf("lyricCandidate missing = (%q, %q)", lid, akey)
	}
}

func TestSaveLyricByOffline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.lrc")
	n, err := SaveLyricBy(model.SongRow{ID: "", Duration: "100"}, p)
	if err != nil || n != 0 {
		t.Fatalf("SaveLyricBy empty id = (%d, %v), want (0, nil)", n, err)
	}
	n, err = SaveLyricBy(model.SongRow{ID: "abc"}, p)
	if err != nil || n != 0 {
		t.Fatalf("SaveLyricBy missing duration = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file should not exist after empty save: %v", err)
	}
}

func TestProbeRowOfflineNoop(t *testing.T) {
	row := model.SongRow{ID: "abc", Ext: "flac", SizeText: "1.00 MB", Bytes: 1048576, URL: "http://x"}
	ProbeRow(context.Background(), &row)
	if row.URL != "http://x" {
		t.Errorf("row with ext should be untouched: %#v", row)
	}
	empty := model.SongRow{}
	ProbeRow(context.Background(), &empty)
	if empty.Ext != "" || empty.URL != "" {
		t.Errorf("empty row should be untouched: %#v", empty)
	}
	if _, err := DirectURL(context.Background(), ""); err == nil {
		t.Error("DirectURL empty id should return an error")
	}
}
