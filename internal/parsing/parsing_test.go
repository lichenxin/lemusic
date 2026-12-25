package parsing

import (
	"math"
	"testing"
)

func TestDigitsOnly(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"123", true},
		{"", false},
		{"12a", false},
		{"-12", false},
		{" 12", false},
	}
	for _, c := range cases {
		if got := DigitsOnly(c.in); got != c.want {
			t.Errorf("DigitsOnly(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseUint(t *testing.T) {
	if n, err := ParseUint("2026"); err != nil || n != 2026 {
		t.Errorf("ParseUint(2026) = %d, %v", n, err)
	}
	if _, err := ParseUint("20x6"); err != ErrParse {
		t.Errorf("ParseUint(20x6) err = %v, want ErrParse", err)
	}
}

func TestParseSecs(t *testing.T) {
	s1, err := ParseSecs("00:12.34")
	if err != nil || math.Abs(s1-12.34) > 1e-9 {
		t.Errorf("ParseSecs(00:12.34) = %v, %v", s1, err)
	}
	s2, err := ParseSecs("01:05")
	if err != nil || s2 != 65 {
		t.Errorf("ParseSecs(01:05) = %v, %v", s2, err)
	}
	s3, err := ParseSecs("00:00.001")
	if err != nil || math.Abs(s3-0.001) > 1e-9 {
		t.Errorf("ParseSecs(00:00.001) = %v, %v", s3, err)
	}
	for _, bad := range []string{"ti:歌名", "1234", "12:34:56", " 12:34"} {
		if _, err := ParseSecs(bad); err == nil {
			t.Errorf("ParseSecs(%q) should fail", bad)
		}
	}
}

func TestParseMillis(t *testing.T) {
	v, err := ParseMillis("1500")
	if err != nil || v != 1.5 {
		t.Errorf("ParseMillis(1500) = %v, %v", v, err)
	}
	if _, err := ParseMillis("15.0"); err == nil {
		t.Errorf("ParseMillis(15.0) should fail")
	}
}

func TestParseWordSpan(t *testing.T) {
	sc1 := DefaultWordScale()
	w1, err := ParseWordSpan("1000,500", sc1)
	if err != nil || w1.Start != 0.75 || w1.Dur != 0.25 {
		t.Errorf("ParseWordSpan(1000,500) = %+v, %v", w1, err)
	}
	w2, err := ParseWordSpan("00:10.00,500", sc1)
	if err != nil || w2.Start != 10 {
		t.Errorf("ParseWordSpan(mm:ss) = %+v, %v", w2, err)
	}
	if _, err := ParseWordSpan("abc,500", sc1); err == nil {
		t.Errorf("ParseWordSpan(abc,500) should fail")
	}
	sc2 := ParseKuwoScale("[kuwo:110]\n[00:04.990]<1996,-1996>词")
	if sc2.A != 7 || sc2.B != 2 {
		t.Errorf("ParseKuwoScale = %+v", sc2)
	}
	w3, err := ParseWordSpan("1996,-1996", sc2)
	if err != nil || w3.Start != 0 || w3.Dur != 0.998 {
		t.Errorf("ParseWordSpan kuwo = %+v, %v", w3, err)
	}
	sc0 := ParseKuwoScale("[kuwo:0]\n[00:01.00]x")
	if sc0.A != 1 || sc0.B != 1 {
		t.Errorf("ParseKuwoScale([kuwo:0]) = %+v", sc0)
	}
	if _, err := ParseWordSpan("", sc1); err == nil {
		t.Errorf("ParseWordSpan(\"\") should fail")
	}
}

func TestAtAndTail(t *testing.T) {
	row := []string{"kuwo", "歌名", "歌手", "专辑", "229", "flac", "52.8MB", "55372096"}
	if got := AtInt(row, 7, -1); got != 55372096 {
		t.Errorf("AtInt(7) = %d", got)
	}
	if got := AtInt(row, 99, -1); got != -1 {
		t.Errorf("AtInt(99) = %d", got)
	}
	if got := AtInt(row, -1, -1); got != -1 {
		t.Errorf("AtInt(-1) = %d", got)
	}
	if got := AtInt([]string{"a", "abc"}, 1, -1); got != -1 {
		t.Errorf("AtInt(abc) = %d", got)
	}
	if got := AtInt([]string{"a", "12.9"}, 1, -1); got != -1 {
		t.Errorf("AtInt(12.9) = %d", got)
	}
	if got := AtInt([]string{"a", "-5"}, 1, -1); got != -1 {
		t.Errorf("AtInt(-5) = %d", got)
	}
	if got := At(row, 42, "?"); got != "?" {
		t.Errorf("At(42) = %q", got)
	}
	if got := TailFrom([]string{"a", "b", "c", "d"}, 2); len(got) != 2 || got[0] != "c" || got[1] != "d" {
		t.Errorf("TailFrom = %v", got)
	}
	if got := TailFrom([]string{"a"}, 9); len(got) != 0 {
		t.Errorf("TailFrom(9) = %v", got)
	}
	if got := TailFrom([]string{"a"}, -1); len(got) != 0 {
		t.Errorf("TailFrom(-1) = %v", got)
	}
}
