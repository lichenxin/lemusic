package parsing

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// ErrParse is returned when a value does not match the strict expected shape.
var ErrParse = errors.New("parse error")

// DigitsOnly reports whether s is a non-empty string of ASCII digits.
func DigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ParseUint strictly parses a non-negative integer.
func ParseUint(s string) (int, error) {
	if !DigitsOnly(s) {
		return 0, ErrParse
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, ErrParse
	}
	return n, nil
}

// ParseSecs parses a lyric time tag "mm:ss", "mm:ss.x" or "mm:ss.xxx".
// It does not trim and rejects any trailing characters.
func ParseSecs(tag string) (float64, error) {
	c := []rune(tag)
	mm, i, d := 0, 0, 0
	for i < len(c) && c[i] >= '0' && c[i] <= '9' {
		mm = mm*10 + int(c[i]-'0')
		i++
		d++
	}
	if d == 0 {
		return 0, ErrParse
	}
	if i >= len(c) || c[i] != ':' {
		return 0, ErrParse
	}
	i++
	ss, d := 0, 0
	for i < len(c) && c[i] >= '0' && c[i] <= '9' {
		ss = ss*10 + int(c[i]-'0')
		i++
		d++
	}
	if d == 0 {
		return 0, ErrParse
	}
	frac := 0.0
	if i < len(c) && c[i] == '.' {
		i++
		cs, n := 0, 0
		for i < len(c) && c[i] >= '0' && c[i] <= '9' {
			cs = cs*10 + int(c[i]-'0')
			i++
			n++
		}
		if n > 0 {
			frac = float64(cs) / math.Pow(10, float64(n))
		}
	}
	if i != len(c) {
		return 0, ErrParse
	}
	return float64(mm*60+ss) + frac, nil
}

// ParseMillis parses a pure millisecond count into seconds.
func ParseMillis(s string) (float64, error) {
	n, err := ParseUint(s)
	if err != nil {
		return 0, ErrParse
	}
	return float64(n) / 1000.0, nil
}

// WordSpan is a karaoke word's start time and duration in seconds.
type WordSpan struct {
	Start float64
	Dur   float64
}

// WordScale is the encoding scale from a "[kuwo:N]" line.
type WordScale struct {
	A int
	B int
}

// DefaultWordScale returns the 1/1 fallback scale.
func DefaultWordScale() WordScale {
	return WordScale{A: 1, B: 1}
}

// ParseKuwoScale reads the "[kuwo:N]" octal scale from raw lyrics.
func ParseKuwoScale(raw string) WordScale {
	w := DefaultWordScale()
	if raw == "" || !strings.Contains(raw, "[kuwo:") {
		return w
	}
	lines := strings.Split(raw, "\n")
	for _, ln := range lines {
		s := strings.TrimSpace(ln)
		if !strings.HasPrefix(s, "[kuwo:") {
			continue
		}
		e := strings.Index(s, "]")
		if e > 6 {
			num := strings.TrimSpace(s[6:e])
			v := 0
			ok := len(num) > 0
			for _, cp := range []rune(num) {
				if cp < '0' || cp > '7' {
					ok = false
					break
				}
				v = v*8 + int(cp-'0')
			}
			if ok && v > 0 {
				a := v / 10
				b := v % 10
				if a == 0 || b == 0 {
					a, b = 1, 1
				}
				w.A, w.B = a, b
			}
		}
		break
	}
	return w
}

// ParseWordSpan parses a karaoke word tag "<x,y>" using the given scale.
func ParseWordSpan(tag string, sc WordScale) (WordSpan, error) {
	if tag == "" {
		return WordSpan{}, ErrParse
	}
	parts := strings.Split(tag, ",")
	if len(parts) < 2 {
		return WordSpan{}, ErrParse
	}
	xa := strings.TrimSpace(parts[0])
	if t, err := ParseSecs(xa); err == nil {
		return WordSpan{Start: t, Dur: 0}, nil
	}
	xc := []rune(xa)
	q := 0
	xok := len(xc) > 0
	if xok && xc[0] == '-' {
		q = 1
	}
	if q >= len(xc) {
		xok = false
	}
	for xok && q < len(xc) {
		if xc[q] < '0' || xc[q] > '9' {
			xok = false
		}
		q++
	}
	if !xok {
		return WordSpan{}, ErrParse
	}
	x, err := strconv.Atoi(xa)
	if err != nil {
		return WordSpan{}, ErrParse
	}
	y, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		y = 0
	}
	sa, sb := sc.A, sc.B
	if sa <= 0 {
		sa = 1
	}
	if sb <= 0 {
		sb = 1
	}
	sumv := math.Abs(float64(x + y))
	diffv := math.Abs(float64(x - y))
	return WordSpan{
		Start: sumv / float64(sa*2) / 1000.0,
		Dur:   diffv / float64(sb*2) / 1000.0,
	}, nil
}

// At returns the i-th row element or dflt when out of range.
func At(row []string, i int, dflt string) string {
	if i < 0 || i >= len(row) {
		return dflt
	}
	return row[i]
}

// AtInt returns the i-th row element as a non-negative integer, or dflt.
func AtInt(row []string, i int, dflt int) int {
	s := At(row, i, "")
	if !DigitsOnly(s) {
		return dflt
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return dflt
	}
	return n
}

// TailFrom returns the slice of row starting at index i; out of range -> empty.
func TailFrom(row []string, i int) []string {
	out := []string{}
	if i < 0 {
		return out
	}
	for k := i; k < len(row); k++ {
		out = append(out, row[k])
	}
	return out
}
