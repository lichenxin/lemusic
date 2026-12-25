package yinyueku

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lichenxin/lemusic/internal/model"
)

func searchBody() string {
	b := `[{"id":509781655,"name":"想你就写信 (Live)","artist":["周杰伦","李硕","张鑫"],`
	b += `"album":"中国新歌声第二季 第13期","pic_id":"109951163038292176","url_id":509781655,`
	b += `"lyric_id":509781655,"source":"netease","sign":"50.lE0OubB4Io"},`
	b += `{"id":5257138,"name":"屋顶","artist":["周杰伦","温岚","吴宗宪"],`
	b += `"album":"男女情歌对唱冠军全记录","pic_id":"109951165671182684","url_id":5257138,`
	b += `"lyric_id":5257138,"source":"netease","sign":"86iypIrrjErTo"}]`
	return b
}

func urlBody() string {
	b := `{"url":"https://m801.music.126.net/20261009191651/2db185af10c54cf562bee62c8cfb674f/`
	b += `jdymusic/obj/wo3DlMOGwrbDjj7DisKw/9444693488/94b2/45cb/21d6/9e34cbd9902ee8a917e6d0781557b94e.mp3`
	b += `?vuutv=AqgoBtBo130PJIh2mzRzCcLn/GSFbudg5gmzKPz7lAuUVZn0Sjo8i9kHpNQRgvgNpn7T72JX+12iDgPN7hzlcYWNT/dRPrxbMCIX5vCLzLM="}`
	return b
}

func hasIllegal(s string) bool {
	for _, c := range []string{"\\", "/", ":", "*", "?", "\"", "<", ">", "|", " "} {
		if strings.Contains(s, c) {
			return true
		}
	}
	return false
}

func TestConstantsAndTools(t *testing.T) {
	if got := APIURL(); got != "http://yinyueku.cn/api.php" {
		t.Fatalf("APIURL() = %q", got)
	}
	if !strings.HasPrefix(APIURL(), "http://") {
		t.Fatalf("APIURL must stay http: %q", APIURL())
	}
	if got := UserAgent(); !strings.Contains(got, "Chrome/134.0.0.0") {
		t.Fatalf("unexpected UA: %q", got)
	}
	h := Headers()
	if h == nil || h["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Fatalf("headers = %#v", h)
	}
}

func TestMakeIDAndParseID(t *testing.T) {
	if got, want := MakeID("netease", "5257138", "86iypIrrjErTo", "5257138"), "netease#5257138#86iypIrrjErTo#5257138"; got != want {
		t.Fatalf("MakeID = %q, want %q", got, want)
	}
	cid := MakeID("netease", "509781655", "50.lE0OubB4Io", "509781655")
	if hasIllegal(cid) {
		t.Fatalf("composite id contains illegal chars: %q", cid)
	}

	p := ParseID("netease#5257138#86iypIrrjErTo#5257138")
	if len(p) != 4 || p[0] != "netease" || p[1] != "5257138" || p[2] != "86iypIrrjErTo" || p[3] != "5257138" {
		t.Fatalf("ParseID full = %#v", p)
	}

	p2 := ParseID("netease#5257138")
	if len(p2) != 4 || p2[0] != "netease" || p2[1] != "5257138" || p2[2] != "" || p2[3] != "" {
		t.Fatalf("ParseID short = %#v", p2)
	}
	p3 := ParseID("")
	if len(p3) != 4 || p3[0] != "" || p3[1] != "" || p3[2] != "" || p3[3] != "" {
		t.Fatalf("ParseID empty = %#v", p3)
	}
	p4 := ParseID("netease#")
	if len(p4) != 4 || p4[0] != "netease" || p4[1] != "" {
		t.Fatalf("ParseID trailing sep = %#v", p4)
	}
	p5 := ParseID("a#b#c#d#e")
	if len(p5) != 4 || p5[3] != "d#e" {
		t.Fatalf("ParseID extra sep = %#v", p5)
	}
}

func TestParseSearchFixture(t *testing.T) {
	rows := ParseSearch(searchBody())
	if len(rows) != 2 {
		t.Fatalf("ParseSearch len = %d, want 2", len(rows))
	}
	r0 := rows[0]
	if got := len(r0.ToRow()); got != 10 {
		t.Fatalf("row segment count = %d, want 10", got)
	}
	if r0.ID != "netease#509781655#50.lE0OubB4Io#509781655" {
		t.Errorf("row0 ID = %q", r0.ID)
	}
	if r0.Name != "想你就写信 (Live)" {
		t.Errorf("row0 name = %q", r0.Name)
	}
	if r0.Artist != "周杰伦/李硕/张鑫" {
		t.Errorf("row0 artist = %q", r0.Artist)
	}
	if r0.Album != "中国新歌声第二季 第13期" {
		t.Errorf("row0 album = %q", r0.Album)
	}
	if r0.Duration != "0" {
		t.Errorf("row0 duration = %q", r0.Duration)
	}
	if r0.Ext != "" {
		t.Errorf("row0 ext = %q", r0.Ext)
	}
	if r0.Bytes != 0 || model.RowBytesText(r0.ToRow()) != "0" {
		t.Errorf("row0 bytes = %d / %q", r0.Bytes, model.RowBytesText(r0.ToRow()))
	}
	if r0.Src != "yinyueku" {
		t.Errorf("row0 src = %q", r0.Src)
	}
	if r0.URL != "" {
		t.Errorf("row0 url = %q", r0.URL)
	}
	if model.RowHasSize(r0.ToRow()) {
		t.Error("row0 should not have size before probing")
	}
	if rows[1].ID != "netease#5257138#86iypIrrjErTo#5257138" {
		t.Errorf("row1 ID = %q", rows[1].ID)
	}
}

func TestParseSearchFallbacksAndDirty(t *testing.T) {
	noLyricid := `[{"id":7,"name":"x","artist":["a"],"album":"b","source":"kugou","sign":"s"}]`
	rows2 := ParseSearch(noLyricid)
	if len(rows2) != 1 || rows2[0].ID != "kugou#7#s#7" {
		t.Fatalf("missing lyric_id fallback = %#v", rows2)
	}

	noSource := `[{"id":7,"name":"x","sign":"s"},{"id":9,"name":"y","source":"netease","sign":"t"}]`
	rows3 := ParseSearch(noSource)
	if len(rows3) != 1 {
		t.Fatalf("missing source rows = %d, want 1", len(rows3))
	}

	for _, body := range []string{"[]", "{}", "<html>502</html>"} {
		if got := ParseSearch(body); len(got) != 0 {
			t.Errorf("ParseSearch(%q) len = %d, want 0", body, len(got))
		}
	}
}

func TestParseSearchEscaped(t *testing.T) {
	esc := `[{"id":5257138,"name":"\u5c4b\u9876","artist":["\u5468\u6770\u4f26","\u6e29\u5c9a"],`
	esc += `"album":"\u7537\u5973\u60c5\u6b4c","lyric_id":5257138,`
	esc += `"source":"netease","sign":"86iypIrrjErTo"}]`
	re := ParseSearch(esc)
	if len(re) != 1 {
		t.Fatalf("escaped rows = %d, want 1", len(re))
	}
	if re[0].Name != "屋顶" || re[0].Artist != "周杰伦/温岚" || re[0].Album != "男女情歌" {
		t.Fatalf("escaped fields = %#v", re[0])
	}
	if re[0].ID != "netease#5257138#86iypIrrjErTo#5257138" {
		t.Fatalf("escaped ID = %q", re[0].ID)
	}
}

func TestParseSearchBoundaries(t *testing.T) {
	body := `[
		null,
		"not an object",
		{"name":"missing id","source":"netease","sign":"s"},
		{"id":12,"source":"","name":"missing source"},
		{"id":12,"source":"tencent","sign":0,"lyric_id":"","name":"n","album":"a","artist":"not-array"},
		{"id":"13","source":"kugou","sign":"sg","lyric_id":99,"name":"m","artist":["", "A", "B", null, 3]}
	]`
	rows := ParseSearch(body)
	if len(rows) != 2 {
		t.Fatalf("boundary rows = %d, want 2: %#v", len(rows), rows)
	}
	if rows[0].ID != "tencent#12#0#12" || rows[0].Artist != "" {
		t.Errorf("boundary row0 = %#v", rows[0])
	}
	if rows[1].ID != "kugou#13#sg#99" || rows[1].Artist != "A/B/3" {
		t.Errorf("boundary row1 = %#v", rows[1])
	}
	if got := ParseSearch(`null`); len(got) != 0 {
		t.Errorf("null root rows = %d", len(got))
	}
}

func TestParseURLFixture(t *testing.T) {
	want := "https://m801.music.126.net/20261009191651/2db185af10c54cf562bee62c8cfb674f/jdymusic/obj/wo3DlMOGwrbDjj7DisKw/9444693488/94b2/45cb/21d6/9e34cbd9902ee8a917e6d0781557b94e.mp3" +
		"?vuutv=AqgoBtBo130PJIh2mzRzCcLn/GSFbudg5gmzKPz7lAuUVZn0Sjo8i9kHpNQRgvgNpn7T72JX+12iDgPN7hzlcYWNT/dRPrxbMCIX5vCLzLM="
	if got := ParseURL(urlBody()); got != want {
		t.Fatalf("ParseURL = %q", got)
	}
	cases := []struct {
		body string
		want string
	}{
		{`{"url":""}`, ""},
		{`{"url":"None"}`, ""},
		{`{"code":1}`, ""},
		{`<html>403</html>`, ""},
		{`http://a.com/x.mp3`, "http://a.com/x.mp3"},
		{`  http://a.com/x.mp3  `, "http://a.com/x.mp3"},
		{`{"url":"  https://x/a.mp3  "}`, "https://x/a.mp3"},
		{`{"url":"ftp://x/a.mp3"}`, ""},
		{`[]`, ""},
		{`null`, ""},
	}
	for _, c := range cases {
		if got := ParseURL(c.body); got != c.want {
			t.Errorf("ParseURL(%q) = %q, want %q", c.body, got, c.want)
		}
	}
}

func TestExtFromURL(t *testing.T) {
	cases := []struct {
		link string
		want string
	}{
		{"https://x/y.mp3?vuutv=abc", "mp3"},
		{"https://x/y.FLAC", "flac"},
		{"http://x/a/b.m4a", "m4a"},
		{"http://x/a.ogg?x=1", "ogg"},
		{"http://x/a.wav", "wav"},
		{"http://x/a.ape", "ape"},
		{"https://x/noext", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := ExtFromURL(c.link); got != c.want {
			t.Errorf("ExtFromURL(%q) = %q, want %q", c.link, got, c.want)
		}
	}
}

func TestMergeTranslation(t *testing.T) {
	cases := []struct {
		name string
		lrc  string
		tly  string
		want string
	}{
		{
			"both lines merged",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
			"[00:12.34]译文一\n[00:20.00]译文二\n",
			"[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n[00:20.00]译文二\r\n",
		},
		{
			"missing translation line",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
			"[00:12.34]译文一\n",
			"[00:12.34]原文一\r\n[00:12.34]译文一\r\n[00:20.00]原文二\r\n",
		},
		{
			"no tlyric returns original unchanged",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
			"",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
		},
		{
			"metadata skipped",
			"[ti:歌名]\n[00:12.34]原文一\n",
			"[00:12.34]译文一\n[ar:歌手]\n译文垃圾\n",
			"[ti:歌名]\r\n[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
		{
			"leading whitespace tag",
			"[00:12.34]原文一\n",
			"  [00:12.34]译文一\n",
			"[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
		{
			"tag with no text skipped",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
			"[00:12.34]\n",
			"[00:12.34]原文一\n[00:20.00]原文二\n",
		},
		{
			"invalid timestamp shape ignored",
			"[00:09]好的\n",
			"[01:xx]乱码\n[12]乱码\n",
			"[00:09]好的\n",
		},
		{
			"empty lines",
			"\n[00:12.34]原文一\n\n",
			"\n[00:12.34]译文一\n\n",
			"[00:12.34]原文一\r\n[00:12.34]译文一\r\n",
		},
	}
	for _, c := range cases {
		if got := mergeTranslation(c.lrc, c.tly); got != c.want {
			t.Errorf("%s:\n got = %q\nwant = %q", c.name, got, c.want)
		}
	}

	merged := mergeTranslation("[00:12.34]原文一\n", "[00:12.34]译文一\n")
	if strings.Contains(strings.ReplaceAll(merged, "\r\n", ""), "\n") {
		t.Errorf("merged output has bare LF: %q", merged)
	}
}

func TestLyricOfflineGuards(t *testing.T) {
	if got := FetchLyric(""); got != "" {
		t.Errorf("FetchLyric empty = %q", got)
	}
	if got := FetchLyric("#123"); got != "" {
		t.Errorf("FetchLyric missing source = %q", got)
	}
	if got := FetchLyric("abc"); got != "" {
		t.Errorf("FetchLyric missing id = %q", got)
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

func TestDirectURLAndProbeRowOfflineGuards(t *testing.T) {
	ctx := context.Background()
	for _, id := range []string{"", "#", "netease"} {
		if link, err := DirectURL(ctx, id); err == nil || link != "" {
			t.Errorf("DirectURL(%q) = (%q, %v), want empty + error", id, link, err)
		}
	}

	row := model.SongRow{ID: "netease", Ext: "", URL: "keep"}
	ProbeRow(ctx, &row)
	if row.URL != "keep" || row.Ext != "" {
		t.Errorf("ProbeRow malformed id changed row: %#v", row)
	}

	probed := model.SongRow{ID: "netease", Ext: "flac", URL: "orig", Bytes: 123, SizeText: "1 KB"}
	ProbeRow(ctx, &probed)
	if probed.URL != "orig" || probed.Ext != "flac" || probed.Bytes != 123 || probed.SizeText != "1 KB" {
		t.Errorf("ProbeRow should skip rows that already have ext: %#v", probed)
	}

	ProbeRow(ctx, nil)
}
