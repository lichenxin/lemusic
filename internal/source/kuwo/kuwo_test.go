package kuwo

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestUserAgentAndHeaders(t *testing.T) {
	if !strings.Contains(UserAgent(), "Chrome/148.0.0.0") {
		t.Fatalf("unexpected UA: %q", UserAgent())
	}
	h := Headers()
	if h == nil || len(h) != 0 {
		t.Fatalf("headers = %#v, want empty map", h)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		secs int
		want string
	}{
		{-1, "-:-"},
		{0, "-:-"},
		{5, "0:05"},
		{65, "1:05"},
		{269, "4:29"},
	}
	for _, c := range cases {
		if got := FormatDuration(c.secs); got != c.want {
			t.Errorf("FormatDuration(%d) = %q, want %q", c.secs, got, c.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	raw := `  a/b\c:d*e?f"g<h>i|j  `
	got := SanitizeFilename(raw)
	want := "a_b_c_d_e_f_g_h_i_j"
	if got != want {
		t.Fatalf("SanitizeFilename(%q) = %q, want %q", raw, got, want)
	}
}

func TestParseCellSize(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"", -1},
		{"43.64Mb", 45759856},
		{"999.06Kb", 1023037},
		{"1.5Gb", 1610612736},
		{"2MB", 2097152},
		{"512b", 512},
		{" 7.73Mb ", 8105492},
		{"zpMb", -1},
		{"Mb", -1},
		{"1.2.3Mb", -1},
		{"abcKb", -1},
		{"1e3Mb", -1},
		{"123", -1},
	}
	for _, c := range cases {
		if got := ParseCellSize(c.raw); got != c.want {
			t.Errorf("ParseCellSize(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
	if got := ParseSizeBytes("zpMb"); got != 0 {
		t.Errorf("ParseSizeBytes(zpMb) = %d, want 0", got)
	}
	if got := ParseSizeBytes("999.06Kb"); got != 1023037 {
		t.Errorf("ParseSizeBytes(999.06Kb) = %d, want 1023037", got)
	}
}

func TestExtFromURL(t *testing.T) {
	cases := []struct {
		link string
		want string
	}{
		{"http://x/a.FLAC?bitrate$2000", "flac"},
		{"http://x/a.mp3?x=1", "mp3"},
		{"https://x/b.m4a", "m4a"},
		{"http://x/c.ogg", "ogg"},
		{"http://x/d.wav", "wav"},
		{"http://x/e.ape", "ape"},
		{"http://x/f.txt", ""},
		{"http://x/noext", ""},
	}
	for _, c := range cases {
		if got := ExtFromURL(c.link); got != c.want {
			t.Errorf("ExtFromURL(%q) = %q, want %q", c.link, got, c.want)
		}
	}
}

func TestIsTrialPreviewSize(t *testing.T) {
	if !IsTrialPreviewSize(252992) || !IsTrialPreviewSize(208879) {
		t.Fatal("known preview sizes should be true")
	}
	for _, sz := range []int{0, 252991, 208880, 1024} {
		if IsTrialPreviewSize(sz) {
			t.Errorf("IsTrialPreviewSize(%d) = true, want false", sz)
		}
	}
}

func TestParseSongs(t *testing.T) {
	body := `{
		"abslist": [
			{"MUSICRID":"MUSIC_123","SONGNAME":"晴天","ARTIST":"周杰伦","ALBUM":"叶惠美","DURATION":269,
			 "MINFO":"level:standard,bitrate:128,format:mp3,size:7.73Mb;level:exhigh,bitrate:320,format:mp3,size:12.34Mb;level:lossless,bitrate:2000,format:flac,size:43.64Mb"},
			{"MUSICRID":"MUSIC_456","SONGNAME":"青衣","ARTIST":"某人","ALBUM":"","DURATION":"200",
			 "MINFO":"level:h,bitrate:128,format:mp3,size:999.06Kb"},
			{"MUSICRID":"MUSIC_789","SONGNAME":"臻品","ARTIST":"A","ALBUM":"B","DURATION":100,
			 "MINFO":"level:zp,format:mflac,size:zpMb"},
			{"MUSICRID":"","SONGNAME":"没有 ID"},
			"not an object",
			{"MUSICRID":"MUSIC_999","SONGNAME":"大写格式","DURATION":0,
			 "MINFO":"level:a,format:MP3,size:1MB;level:b,format:FLAC,size:2MB"}
		]
	}`

	songs := ParseSongs(body)
	if len(songs) != 4 {
		t.Fatalf("ParseSongs len = %d, want 4: %#v", len(songs), songs)
	}

	s0 := songs[0]
	if s0.ID != "123" || s0.Name != "晴天" || s0.Artist != "周杰伦" || s0.Album != "叶惠美" {
		t.Errorf("song0 basic fields wrong: %#v", s0)
	}
	if s0.Duration != "269" || s0.Ext != "flac" || s0.SizeText != "43.64 MB" || s0.Bytes != 45759856 {
		t.Errorf("song0 minfo fields wrong: %#v", s0)
	}
	if s0.Src != "kuwo" || s0.URL != "" {
		t.Errorf("song0 src/url wrong: %#v", s0)
	}

	s1 := songs[1]
	if s1.ID != "456" || s1.Duration != "200" || s1.Ext != "mp3" || s1.SizeText != "999.06 KB" || s1.Bytes != 1023037 {
		t.Errorf("song1 dirty-but-valid minfo wrong: %#v", s1)
	}

	s2 := songs[2]
	if s2.ID != "789" || s2.Ext != "" || s2.SizeText != "" || s2.Bytes != 0 {
		t.Errorf("song2 fake size should yield empty size: %#v", s2)
	}

	s3 := songs[3]
	if s3.ID != "999" || s3.Ext != "flac" || s3.SizeText != "2 MB" || s3.Bytes != 2097152 {
		t.Errorf("song3 uppercase format/largest level wrong: %#v", s3)
	}

	if got := ParseSongs("not json"); len(got) != 0 {
		t.Errorf("invalid json -> %#v, want empty", got)
	}
	if got := ParseSongs(`{"abslist":{}}`); len(got) != 0 {
		t.Errorf("abslist non-array -> %#v, want empty", got)
	}
	if got := ParseSongs(`{"result":[]}`); len(got) != 0 {
		t.Errorf("missing abslist -> %#v, want empty", got)
	}
}

func TestSearchURL(t *testing.T) {
	raw := SearchURL("周杰伦 晴天", 10)
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse search url: %v", err)
	}
	if u.Scheme != "http" || u.Host != "www.kuwo.cn" || u.Path != "/search/searchMusicBykeyWord" {
		t.Fatalf("unexpected search url base: %s", raw)
	}
	q := u.Query()
	want := map[string]string{
		"vipver":             "1",
		"client":             "kt",
		"ft":                 "music",
		"cluster":            "0",
		"strategy":           "2012",
		"encoding":           "utf8",
		"rformat":            "json",
		"mobi":               "1",
		"issubtitle":         "1",
		"show_copyright_off": "1",
		"pn":                 "0",
		"rn":                 "10",
		"all":                "周杰伦 晴天",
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

func TestExtractURLFromMobi(t *testing.T) {
	body := "format=flac\n bitrate=2000\n url=http://kw-er.kuwo.cn/a.flac?bitrate$2000&format$flac&x\n"
	want := "http://kw-er.kuwo.cn/a.flac?bitrate"
	if got := extractURLFromMobi(body); got != want {
		t.Fatalf("extractURLFromMobi = %q, want %q", got, want)
	}
	body2 := "url=http://example.com/b.mp3 other\n"
	if got := extractURLFromMobi(body2); got != "http://example.com/b.mp3" {
		t.Fatalf("extractURLFromMobi space cut = %q", got)
	}
	if got := extractURLFromMobi("format=mp3\n"); got != "" {
		t.Fatalf("extractURLFromMobi missing = %q, want empty", got)
	}
}

func TestDesGoldVectors(t *testing.T) {
	cases := []struct {
		plain  string
		hexOut string
		b64    string
	}{
		{"A", "95107a178705ab6e", "lRB6F4cFq24="},
		{"ABCDEFG", "73bdbc82ee419139", "c728gu5BkTk="},
		{"ABCDEFGH", "a0f03aec7f26f6f46a63488853e41dd1", "oPA67H8m9vRqY0iIU+Qd0Q=="},
		{"ABCDEFGHI", "a0f03aec7f26f6f481bb1496b8e14135", "oPA67H8m9vSBuxSWuOFBNQ=="},
		{"0123456789abcdef", "747dbedb1b9dd64a483c7a4d984c81fb6a63488853e41dd1", "dH2+2xud1kpIPHpNmEyB+2pjSIhT5B3R"},
	}
	for _, c := range cases {
		gotHex := hex.EncodeToString(cryptBytes([]byte(c.plain), 0))
		if gotHex != c.hexOut {
			t.Errorf("cryptBytes(%q) hex = %s, want %s", c.plain, gotHex, c.hexOut)
		}
		if got := EncryptQuery(c.plain); got != c.b64 {
			t.Errorf("EncryptQuery(%q) = %s, want %s", c.plain, got, c.b64)
		}
		if again := EncryptQuery(c.plain); again != c.b64 {
			t.Errorf("EncryptQuery(%q) not deterministic: %s vs %s", c.plain, again, c.b64)
		}
	}

	plain := "ABCDEFGHI"
	enc := cryptBytes([]byte(plain), 0)
	dec := cryptBytes(enc, 1)
	if len(dec) != 16 || string(dec[:len(plain)]) != plain {
		t.Fatalf("decrypt roundtrip failed: %q", string(dec))
	}
	for _, b := range dec[len(plain):] {
		if b != 0 {
			t.Fatalf("padding bytes not zero: %v", dec[len(plain):])
		}
	}
}

func encodeXorBase64(plain string) string {
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(plain))
	if err != nil {
		panic(err)
	}
	key := []byte(lyricKey)
	for i := range gb {
		gb[i] ^= key[i%len(key)]
	}
	return base64.StdEncoding.EncodeToString(gb)
}

func makeZlibResponse(payload []byte) []byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	if _, err := zw.Write(payload); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	out := []byte("tp=content\r\npath=x\r\nscore=5\r\n\r\n")
	return append(out, buf.Bytes()...)
}

func TestLyricParams(t *testing.T) {
	base := "user=12345,web,web,web&requester=localhost&req=1&rid=MUSIC_123"
	checkDecode := func(params, want string) {
		t.Helper()
		if strings.Contains(params, "+") {
			t.Fatalf("params contains raw '+': %s", params)
		}
		raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(params, "%2B", "+"))
		if err != nil {
			t.Fatalf("base64 decode params: %v", err)
		}
		key := []byte(lyricKey)
		for i := range raw {
			raw[i] ^= key[i%len(key)]
		}
		if string(raw) != want {
			t.Fatalf("decoded params = %q, want %q", string(raw), want)
		}
	}
	checkDecode(LyricParams("123"), base)
	checkDecode(LyricParamsLrcx("123"), base+"&lrcx=1")
}

func TestDecodeLyricBody(t *testing.T) {
	sample := "[ti:测试]\r\n[00:01.00]你好\r\n"
	gb, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(sample))
	if err != nil {
		t.Fatalf("gb18030 encode: %v", err)
	}
	resp := string(makeZlibResponse(gb))
	if got := DecodeLyricBody(resp); got != sample {
		t.Fatalf("DecodeLyricBody = %q, want %q", got, sample)
	}

	lf := "tp=content\n\n" + string(makeZlibResponse(gb)[len("tp=content\r\npath=x\r\nscore=5\r\n\r\n"):])
	if got := DecodeLyricBody(lf); got != sample {
		t.Fatalf("DecodeLyricBody LF variant = %q, want %q", got, sample)
	}

	if got := DecodeLyricBody("TP=DENY REQUEST"); got != "" {
		t.Errorf("deny response = %q, want empty", got)
	}
	if got := DecodeLyricBody("tp=content\r\n\r\nxx"); got != "" {
		t.Errorf("bad cmf = %q, want empty", got)
	}
	if got := DecodeLyricBody("tp=content\r\n\r\n\x78\x9cxx"); got != "" {
		t.Errorf("corrupt deflate = %q, want empty", got)
	}
	if got := DecodeLyricBody("tp=content no separator padding padding"); got != "" {
		t.Errorf("missing separator = %q, want empty", got)
	}
}

func TestDecodeLrcxInner(t *testing.T) {
	sample := "[00:10.00]<10000,500>ab<10500,500>cd\n"
	packed := encodeXorBase64(sample)
	if got := DecodeLrcxInner(packed); got != sample {
		t.Fatalf("DecodeLrcxInner ascii = %q, want %q", got, sample)
	}

	sampleCN := "[00:10.00]<10000,500>你好<10500,500>世界\r\n"
	packedCN := encodeXorBase64(sampleCN)
	if got := DecodeLrcxInner(packedCN); got != sampleCN {
		t.Fatalf("DecodeLrcxInner chinese = %q, want %q", got, sampleCN)
	}

	notLyric := encodeXorBase64("这不是歌词也不是时间轴")
	if got := DecodeLrcxInner(notLyric); got != "" {
		t.Errorf("not lyric = %q, want empty", got)
	}
	if got := DecodeLrcxInner(""); got != "" {
		t.Errorf("empty = %q, want empty", got)
	}
	if got := DecodeLrcxInner("@@@not-base64@@@"); got != "" {
		t.Errorf("invalid base64 = %q, want empty", got)
	}
}

func TestFetchLyricEmptyID(t *testing.T) {
	if got := FetchLyric(""); got != "" {
		t.Errorf("FetchLyric empty = %q", got)
	}
	if got := FetchLyricLrcx(""); got != "" {
		t.Errorf("FetchLyricLrcx empty = %q", got)
	}
}

func TestFilterLrcxAndStripTags(t *testing.T) {
	lx := "[00:01.00]<100,100>原<200,100>文\r\n[00:01.00]<0,0>译<0,0>文\r\n"

	if got := FilterLrcx(lx, "orig"); got != "[00:01.00]<100,100>原<200,100>文\r\n" {
		t.Errorf("orig = %q", got)
	}
	if got := FilterLrcx(lx, "trans"); got != "[00:01.00]译文\r\n" {
		t.Errorf("trans = %q", got)
	}
	if got := FilterLrcx(lx, "both"); got != lx {
		t.Errorf("both = %q, want unchanged", got)
	}
	onlyOrig := "[00:01.00]只有原文\r\n"
	if got := FilterLrcx(onlyOrig, "trans"); got != onlyOrig {
		t.Errorf("trans fallback = %q, want %q", got, onlyOrig)
	}
	if got := FilterLrcx(lx, "unknown"); got != lx {
		t.Errorf("unknown mode = %q, want unchanged", got)
	}

	wantClean := "[00:01.00]原文\r\n[00:01.00]译文\r\n"
	if got := StripTagsText(lx); got != wantClean {
		t.Errorf("StripTagsText = %q, want %q", got, wantClean)
	}
	if got := StripTagsText(""); got != "" {
		t.Errorf("StripTagsText empty = %q", got)
	}
}

func TestLrcPath(t *testing.T) {
	cases := []struct {
		audio string
		want  string
	}{
		{"a/b/song.flac", "a/b/song.lrc"},
		{"song.mp3", "song.lrc"},
		{"song", "song.lrc"},
		{"a.b.c.flac", "a.b.c.lrc"},
		{"dir.v1/song", "dir.v1/song.lrc"},
		{`C:\music\song.mp3`, `C:\music\song.lrc`},
	}
	for _, c := range cases {
		if got := LrcPath(c.audio); got != c.want {
			t.Errorf("LrcPath(%q) = %q, want %q", c.audio, got, c.want)
		}
	}
}

func TestSaveLyricEmptyIDOffline(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.lrc")
	n, err := SaveLyric("", p)
	if err != nil || n != 0 {
		t.Fatalf("SaveLyric empty id = (%d, %v), want (0, nil)", n, err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("file should not exist after empty id save: %v", err)
	}
	n, err = SaveLyricMode("", p, "orig")
	if err != nil || n != 0 {
		t.Fatalf("SaveLyricMode empty id = (%d, %v), want (0, nil)", n, err)
	}
}
