package model

import "testing"

func TestSongRowAccessors(t *testing.T) {
	full := []string{"id1", "歌名", "歌手", "专辑", "229", "flac", "52.8MB", "55372096", "kugou", "http://x"}
	if RowID(full) != "id1" || RowName(full) != "歌名" || RowArtist(full) != "歌手" {
		t.Fatalf("basic accessors failed")
	}
	if RowExt(full) != "flac" || RowBytes(full) != 55372096 || RowSrc(full) != "kugou" || RowURL(full) != "http://x" {
		t.Fatalf("ext/bytes/src/url failed")
	}
	if !RowHasSize(full) {
		t.Fatalf("RowHasSize should be true")
	}
	if full[FID] != "id1" || full[FName] != "歌名" || full[FURL] != "http://x" {
		t.Fatalf("index constants mismatch")
	}

	old := full[:8]
	if RowExt(old) != "flac" || RowSrc(old) != "" || RowURL(old) != "" || !RowHasSize(old) {
		t.Fatalf("old row accessors failed")
	}
	if RowHasSize([]string{"id3", "歌名", "歌手", "专辑", "229", "", "", "0", "netease", ""}) {
		t.Fatalf("no-format row should have no size")
	}
	if RowHasSize([]string{"id4", "歌名", "歌手", "专辑", "229", "mp3", "3.2MB", "", "netease", ""}) {
		t.Fatalf("no-bytes row should have no size")
	}
	if RowName(nil) != "" || RowBytes(nil) != 0 || RowHasSize(nil) {
		t.Fatalf("empty row defaults failed")
	}
	if HasField(nil, FID) || HasField(full, 99) {
		t.Fatalf("HasField bounds failed")
	}
	if SrcID(old) != "kuwo" || SrcID(full) != "kugou" {
		t.Fatalf("SrcID failed")
	}
}

func TestSongRowPut(t *testing.T) {
	var r []string
	SetURL(&r, "http://x")
	if len(r) != 10 || RowURL(r) != "http://x" || RowName(r) != "" || RowBytes(r) != 0 {
		t.Fatalf("seturl extend failed: %#v", r)
	}

	old := []string{"id1", "歌名", "歌手", "专辑", "200", "flac", "10 MB", "10485760"}
	if HasField(old, FSrc) {
		t.Fatalf("old row should not have src")
	}
	SetSrc(&old, "kugou")
	if len(old) != 9 || RowSrc(old) != "kugou" || RowURL(old) != "" {
		t.Fatalf("setsrc failed: %#v", old)
	}
	SetURL(&old, "")
	if len(old) != 10 {
		t.Fatalf("seturl after setsrc failed")
	}

	var full []string
	SetID(&full, "sid")
	SetName(&full, "名字")
	SetArtist(&full, "歌手")
	SetAlbum(&full, "专辑")
	SetDuration(&full, "321")
	SetExt(&full, "mp3")
	SetSizeText(&full, "3.21 MB")
	SetBytes(&full, 3365928)
	SetSrc(&full, "qq")
	SetURL(&full, "http://y")
	if RowID(full) != "sid" || RowName(full) != "名字" || RowArtist(full) != "歌手" ||
		RowAlbum(full) != "专辑" || RowDuration(full) != "321" || RowExt(full) != "mp3" ||
		RowSizeText(full) != "3.21 MB" || RowBytes(full) != 3365928 ||
		RowBytesText(full) != "3365928" || RowSrc(full) != "qq" || RowURL(full) != "http://y" {
		t.Fatalf("setter/accessor symmetry failed: %#v", full)
	}

	SetExt(&full, "flac")
	if RowExt(full) != "flac" {
		t.Fatalf("overwrite failed")
	}

	s := FromRow(full)
	if s.Ext != "flac" || s.Bytes != 3365928 {
		t.Fatalf("FromRow failed: %#v", s)
	}
	back := s.ToRow()
	if len(back) != 10 || RowURL(back) != "http://y" {
		t.Fatalf("roundtrip failed: %#v", back)
	}
}

func TestMatchFilter(t *testing.T) {
	r := []string{"id1", "晴天", "周杰伦", "叶惠美", "", "mp3", "3 MB", "3000000"}
	r2 := []string{"id2", "Blue Bird", "Ikimono Gakari", "Single", "", "flac", "30 MB", "30000000"}
	cases := []struct {
		row  []string
		q    string
		want bool
	}{
		{r, "", true},
		{r, "   ", true},
		{r, "晴天", true},
		{r, "周杰伦", true},
		{r, "叶惠美", true},
		{r, "林俊杰", false},
		{r, "晴天 周杰伦", true},
		{r, "晴天　周杰伦", true},
		{r, "晴天 林俊杰", false},
		{r, "歌手:周杰伦", true},
		{r, "歌手:晴天", false},
		{r, "专辑:叶惠美", true},
		{r, "歌名:晴天", true},
		{r, "歌手：周杰伦", true},
		{r2, "blue bird", true},
		{r2, "ARTIST:ikimono", true},
		{r, "乱七八糟:晴天", true},
	}
	for _, c := range cases {
		if got := MatchFilter(c.row, c.q); got != c.want {
			t.Errorf("MatchFilter(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

func TestNamingAndClamps(t *testing.T) {
	SetNameOrder("name_artist")
	if NameBase("晴天", "周杰伦") != "晴天 - 周杰伦" {
		t.Fatalf("default name order failed")
	}
	if NameBase("纯音乐", "") != "纯音乐 - " {
		t.Fatalf("empty artist separator failed")
	}
	SetNameOrder("artist_name")
	if NameBase("晴天", "周杰伦") != "周杰伦 - 晴天" || NameBase("纯音乐", "") != " - 纯音乐" {
		t.Fatalf("artist_name order failed")
	}
	if LabelBase("晴天 - 周杰伦", "name_artist") != "晴天 - 周杰伦" ||
		LabelBase("晴天 - 周杰伦", "artist_name") != "周杰伦 - 晴天" ||
		LabelBase("纯音乐", "artist_name") != "纯音乐" {
		t.Fatalf("LabelBase failed")
	}
	SetNameOrder("name_artist")

	row := []string{"id", "晴天", "周杰伦", "专辑", "", "flac", "10 MB", "10485760"}
	if SongLabel(row) != "晴天 - 周杰伦" || BaseOf(row) != "晴天 - 周杰伦" {
		t.Fatalf("SongLabel/BaseOf failed")
	}
	if SongLabel(row[:2]) != "" || BaseOf(row[:2]) != "" {
		t.Fatalf("short row should give empty label/base")
	}
}

func TestFmtSizeAndSanitize(t *testing.T) {
	if FmtSize(0) != "" || FmtSize(10485760) != "10.00 MB" || FmtSize(1536) != "1 KB" {
		t.Fatalf("FmtSize failed: %q %q", FmtSize(10485760), FmtSize(1536))
	}
	if SanitizeFilename(`a/b:c*d?e"f<g>h|i`) != "a_b_c_d_e_f_g_h_i" {
		t.Fatalf("SanitizeFilename failed: %q", SanitizeFilename(`a/b:c*d?e"f<g>h|i`))
	}
	if FormatDuration(0) != "-:-" || FormatDuration(269) != "4:29" {
		t.Fatalf("FormatDuration failed")
	}
}
