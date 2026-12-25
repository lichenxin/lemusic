package lyric

import (
	"math"
	"testing"
)

func msEq(got, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if int(got[i]*1000.0) != int(want[i]*1000.0) {
			return false
		}
	}
	return true
}

func strEq(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func intEq(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestLrcFromTextGold(t *testing.T) {
	a := LrcFromText("[00:12.34]你好世界")
	if !msEq(a.Secs, []float64{12.34}) || !strEq(a.Texts, []string{"你好世界"}) || len(a.WtLine) != 0 {
		t.Fatalf("standard line: %+v", a)
	}

	b := LrcFromText("[00:12][01:20]同一句")
	if !msEq(b.Secs, []float64{12, 80}) || !strEq(b.Texts, []string{"同一句", "同一句"}) {
		t.Fatalf("multi tag: %+v", b)
	}

	c := LrcFromText("[ti:歌名]\n[ar:歌手]\n[00:05]真歌词")
	if !msEq(c.Secs, []float64{5}) || !strEq(c.Texts, []string{"真歌词"}) {
		t.Fatalf("meta skip: %+v", c)
	}

	d := LrcFromText("[01:05]五分零五秒")
	if !msEq(d.Secs, []float64{65}) {
		t.Fatalf("mm:ss: %+v", d)
	}

	e := LrcFromText("[00:00.00]<1000,500>你<1600,500>好")
	if !msEq(e.Secs, []float64{0}) || !strEq(e.Texts, []string{"你好"}) ||
		!intEq(e.WtLine, []int{0, 0}) || !msEq(e.WtSec, []float64{0.75, 1.05}) ||
		!msEq(e.WtEnd, []float64{1.0, 1.6}) {
		t.Fatalf("karaoke: %+v", e)
	}

	f := LrcFromText("[00:10.00]<00:10.00,0.5>你<00:10.50,0.5>好")
	if !msEq(f.WtSec, []float64{10.0, 10.5}) || !msEq(f.WtEnd, []float64{10.0, 10.5}) {
		t.Fatalf("karaoke mm:ss: %+v", f)
	}

	g := LrcFromText("[00:30.00]原文\n[00:35.00]<0,0>译文")
	if !msEq(g.Secs, []float64{30}) || !strEq(g.Texts, []string{"原文 译文"}) {
		t.Fatalf("translation merge: %+v", g)
	}
	g2 := LrcFromText("[00:30.00]原文<0,0>译文")
	if !strEq(g2.Texts, []string{"原文译文"}) {
		t.Fatalf("inline translation: %+v", g2)
	}

	h := LrcFromText("[abc]x\n[01:xx]y\n[12]z\n[00:09]好的")
	if !msEq(h.Secs, []float64{9}) || !strEq(h.Texts, []string{"好的"}) {
		t.Fatalf("invalid tags: %+v", h)
	}

	i2 := LrcFromText("[00:01.00]a<100 b")
	if !strEq(i2.Texts, []string{"a<100 b"}) {
		t.Fatalf("unclosed tag: %+v", i2)
	}

	j := LrcFromText("第一行\n第二行\n\n第三行")
	if !msEq(j.Secs, []float64{-1, -1, -1}) || !strEq(j.Texts, []string{"第一行", "第二行", "第三行"}) ||
		!j.Untimed || LrcIndexAt(j.Secs, 100.0) != -1 {
		t.Fatalf("plain text: %+v", j)
	}
	j2 := LrcFromText("[ti:歌名]\n[ar:歌手]\n[offset:0]\n[男] 第一句\n第二句")
	if !strEq(j2.Texts, []string{"[男] 第一句", "第二句"}) {
		t.Fatalf("plain meta skip: %+v", j2)
	}
	j3 := LrcFromText("说明文字\n[00:05]真歌词")
	if !msEq(j3.Secs, []float64{5}) || !strEq(j3.Texts, []string{"真歌词"}) || j3.Untimed {
		t.Fatalf("mixed: %+v", j3)
	}
	j4 := LrcFromText("[ti:歌名]\n[ar:歌手]")
	if j4.Untimed || len(j4.Secs) != 0 {
		t.Fatalf("meta only: %+v", j4)
	}

	k := LrcFromText("[kuwo:110]\n[00:04.99]<1996,-1996>词<8982,4990>：")
	if !msEq(k.Secs, []float64{4.99}) || !strEq(k.Texts, []string{"词："}) ||
		!intEq(k.WtLine, []int{0, 0}) || !msEq(k.WtSec, []float64{4.99, 5.988}) ||
		!msEq(k.WtEnd, []float64{5.988, 6.986}) {
		t.Fatalf("kuwo scale: %+v", k)
	}
	k2 := LrcFromText("[kuwo:0]\n[00:01.00]<1000,500>字")
	if !msEq(k2.WtSec, []float64{0.75}) || !msEq(k2.WtEnd, []float64{1.0}) {
		t.Fatalf("kuwo:0 fallback: %+v", k2)
	}
}

func TestWordSungAndIndex(t *testing.T) {
	ws := []float64{1, 2, 3}
	we := []float64{1.5, 2.5, 3.5}
	if got := WordSung(ws, we, 1.25, 3); math.Abs(got-0.5) > 1e-9 {
		t.Errorf("WordSung mid = %v", got)
	}
	if got := WordSung(ws, we, 1.75, 3); math.Abs(got-1.0) > 1e-9 {
		t.Errorf("WordSung pause = %v", got)
	}
	if got := WordSung(ws, we, 4, 3); got != 3 {
		t.Errorf("WordSung end = %v", got)
	}
	if got := LrcIndexAt([]float64{1, 3, 5}, 2); got != 0 {
		t.Errorf("LrcIndexAt = %d", got)
	}
	if got := LrcIndexAt([]float64{1, 3, 5}, 0); got != -1 {
		t.Errorf("LrcIndexAt early = %d", got)
	}
	if got := LrcIndexAt([]float64{-1, -1}, 10); got != -1 {
		t.Errorf("LrcIndexAt untimed = %d", got)
	}
}

func TestHelpers(t *testing.T) {
	if got := WrapUnits("你好世界", 4); !strEq(got, []string{"你好", "世界"}) {
		t.Errorf("WrapUnits = %v", got)
	}
	if got := StripExt("a.b.mp3"); got != "a.b" {
		t.Errorf("StripExt = %q", got)
	}
	if got := SplitArtist("后来 - 刘若英.mp3"); got != "刘若英" {
		t.Errorf("SplitArtist = %q", got)
	}
	if got := SplitTitle("后来 - 刘若英.mp3"); got != "后来" {
		t.Errorf("SplitTitle = %q", got)
	}
	if LyricStage(0, 10, 0, false, false) != 1 {
		t.Errorf("LyricStage intro failed")
	}
	if LyricStage(10, 5, 20, true, true) != 2 {
		t.Errorf("LyricStage interlude failed")
	}
}
