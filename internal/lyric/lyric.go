package lyric

import (
	"sort"
	"strings"

	"github.com/lichenxin/lemusic/internal/parsing"
)

// Lrc is the parsed lyric form, mirroring player Lrc struct.
type Lrc struct {
	Secs    []float64
	Texts   []string
	WtLine  []int
	WtSec   []float64
	WtEnd   []float64
	Untimed bool
}

// WordCountAt returns how many karaoke timings line i has.
func WordCountAt(l Lrc, i int) int {
	c := 0
	for _, v := range l.WtLine {
		if v == i {
			c++
		}
	}
	return c
}

func cpSlice(cps []rune, from, count int) string {
	var b strings.Builder
	last := from + count
	for i := from; i < last; i++ {
		if i >= 0 && i < len(cps) {
			b.WriteRune(cps[i])
		}
	}
	return b.String()
}

func lrcAddLine(line string, out *Lrc, sc parsing.WordScale) {
	if strings.TrimSpace(line) == "" {
		return
	}
	cps := []rune(line)
	var ts []float64
	i := 0
	for i < len(cps) && cps[i] == '[' {
		j := i + 1
		for j < len(cps) && cps[j] != ']' {
			j++
		}
		if j >= len(cps) {
			return
		}
		t, err := parsing.ParseSecs(cpSlice(cps, i+1, j-i-1))
		if err != nil {
			return
		}
		ts = append(ts, t)
		i = j + 1
	}
	if len(ts) == 0 {
		return
	}

	var text strings.Builder
	var wsec, wend []float64
	lastW := -1.0
	lastWEnd := -1.0
	zeroLead := false
	seen := 0
	for i < len(cps) {
		if cps[i] == '<' {
			j := i + 1
			for j < len(cps) && cps[j] != '>' {
				j++
			}
			if j >= len(cps) {
				text.WriteRune('<')
				i++
			} else {
				tag := strings.TrimSpace(cpSlice(cps, i+1, j-i-1))
				if seen == 0 {
					parts := strings.Split(tag, ",")
					if len(parts) > 0 && strings.TrimSpace(parts[0]) == "0" {
						zeroLead = true
					}
				}
				if w, err := parsing.ParseWordSpan(tag, sc); err == nil {
					lastW = w.Start
					lastWEnd = w.Start + w.Dur
				}
				seen++
				i = j + 1
			}
		} else {
			text.WriteRune(cps[i])
			if lastW >= 0 {
				wsec = append(wsec, lastW)
				wend = append(wend, lastWEnd)
			}
			i++
		}
	}
	txt := strings.TrimSpace(text.String())
	if txt == "" {
		return
	}
	if zeroLead && len(out.Secs) > 0 {
		lastIdx := len(out.Secs) - 1
		out.Texts[lastIdx] = out.Texts[lastIdx] + " " + txt
		return
	}
	for _, t := range ts {
		out.Secs = append(out.Secs, t)
		out.Texts = append(out.Texts, txt)
		li := len(out.Secs) - 1
		for k := range wsec {
			out.WtLine = append(out.WtLine, li)
			out.WtSec = append(out.WtSec, wsec[k])
			out.WtEnd = append(out.WtEnd, wend[k])
		}
	}
}

func lrcSort(out *Lrc) {
	n := len(out.Secs)
	if n <= 1 {
		return
	}
	ord := make([]int, n)
	for i := range ord {
		ord[i] = i
	}
	sort.SliceStable(ord, func(a, b int) bool {
		return out.Secs[ord[a]] < out.Secs[ord[b]]
	})
	ns := make([]float64, n)
	nt := make([]string, n)
	for i := 0; i < n; i++ {
		ns[i] = out.Secs[ord[i]]
		nt[i] = out.Texts[ord[i]]
	}
	out.Secs = ns
	out.Texts = nt
	remap := make([]int, n)
	for i := 0; i < n; i++ {
		remap[ord[i]] = i
	}
	var nwl []int
	var nws, nwe []float64
	for i := 0; i < n; i++ {
		for k := 0; k < len(out.WtLine); k++ {
			if remap[out.WtLine[k]] == i {
				nwl = append(nwl, i)
				nws = append(nws, out.WtSec[k])
				nwe = append(nwe, out.WtEnd[k])
			}
		}
	}
	out.WtLine = nwl
	out.WtSec = nws
	out.WtEnd = nwe
}

func lrcFixWords(out *Lrc) {
	n := len(out.Secs)
	if n <= 0 || len(out.WtLine) == 0 {
		return
	}
	var nl []int
	var ns, ne []float64
	for i := 0; i < n; i++ {
		var raw, rawe []float64
		for k := 0; k < len(out.WtLine); k++ {
			if out.WtLine[k] == i {
				raw = append(raw, out.WtSec[k])
				rawe = append(rawe, out.WtEnd[k])
			}
		}
		if len(raw) == 0 {
			continue
		}
		lt := out.Secs[i]
		nt := lt + 30.0
		for jj := i + 1; jj < n; jj++ {
			hasw := false
			for kk2 := 0; kk2 < len(out.WtLine); kk2++ {
				if out.WtLine[kk2] == jj {
					hasw = true
					break
				}
			}
			if hasw {
				nt = out.Secs[jj]
				break
			}
		}
		dur := nt - lt
		if dur < 0.3 {
			dur = 0.3
		}
		mx := -1.0
		for j := range raw {
			if raw[j] < mx {
				raw[j] = mx
			} else {
				mx = raw[j]
			}
		}
		first := raw[0]
		last := raw[len(raw)-1]
		limFirst := dur*1.3 + 0.8
		if limFirst < 2.0 {
			limFirst = 2.0
		}
		limSpan := dur*1.6 + 1.0
		if limSpan < 1.5 {
			limSpan = 1.5
		}
		span := last - first
		rel := first <= limFirst && span <= limSpan
		ab := first >= lt-1.0 && first <= lt+limFirst && span <= limSpan
		if ab {
			for m := range raw {
				nl = append(nl, i)
				ns = append(ns, raw[m])
				ne = append(ne, rawe[m])
			}
		} else if rel {
			for m := range raw {
				nl = append(nl, i)
				ns = append(ns, lt+raw[m])
				ne = append(ne, lt+rawe[m])
			}
		}
	}
	out.WtLine = nl
	out.WtSec = ns
	out.WtEnd = ne
}

func lrcTagOnly(cps []rune) bool {
	i := 0
	n := len(cps)
	for i < n && cps[i] == '[' {
		j := i + 1
		for j < n && cps[j] != ']' {
			j++
		}
		if j >= n {
			return false
		}
		i = j + 1
	}
	return i >= n
}

func lrcPlainLines(s string, out *Lrc) {
	for _, ln := range strings.Split(s, "\n") {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if lrcTagOnly([]rune(t)) {
			continue
		}
		out.Secs = append(out.Secs, -1.0)
		out.Texts = append(out.Texts, t)
	}
}

// LrcFromText parses a whole .lrc / lrcx file.
func LrcFromText(raw string) Lrc {
	out := Lrc{
		Secs:   []float64{},
		Texts:  []string{},
		WtLine: []int{},
		WtSec:  []float64{},
		WtEnd:  []float64{},
	}
	if raw == "" {
		return out
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	sc := parsing.ParseKuwoScale(s)
	for _, ln := range lines {
		lrcAddLine(ln, &out, sc)
	}
	lrcSort(&out)
	lrcFixWords(&out)
	if len(out.Secs) == 0 {
		lrcPlainLines(s, &out)
		if len(out.Secs) > 0 {
			out.Untimed = true
		}
	}
	return out
}

// WordSung returns how many characters of a karaoke line have been sung at p.
func WordSung(ws, we []float64, p float64, cnt int) float64 {
	n := len(ws)
	if n <= 0 {
		return 0.0
	}
	res := 0.0
	for m := 0; m < n; m++ {
		if ws[m] <= p {
			e := -1.0
			if m < len(we) {
				e = we[m]
			}
			nx := -1.0
			if m+1 < n {
				nx = ws[m+1]
			}
			if e <= ws[m]+0.001 {
				e = nx
			}
			if e > ws[m]+0.001 && nx > ws[m] && e > nx {
				e = nx
			}
			if e <= ws[m]+0.001 {
				res = float64(m + 1)
			} else if p >= e {
				res = float64(m + 1)
			} else {
				pr := (p - ws[m]) / (e - ws[m])
				if pr > 1.0 {
					pr = 1.0
				}
				res = float64(m) + pr
			}
		}
	}
	if c := float64(cnt); res > c {
		res = c
	}
	return res
}

// LrcIndexAt returns the last index with secs[i] <= sec, skipping negative timestamps.
func LrcIndexAt(secs []float64, sec float64) int {
	hit := -1
	for i, v := range secs {
		if v >= 0.0 {
			if v <= sec {
				hit = i
			} else {
				return hit
			}
		}
	}
	return hit
}

// IsWideCp reports whether a codepoint occupies two half-width units.
func IsWideCp(cp int) bool {
	if cp < 0 {
		return false
	}
	if cp >= 4352 && cp <= 4447 {
		return true
	}
	if cp >= 11904 && cp <= 42191 {
		return true
	}
	if cp >= 44032 && cp <= 55203 {
		return true
	}
	if cp >= 63744 && cp <= 64255 {
		return true
	}
	if cp >= 65072 && cp <= 65135 {
		return true
	}
	if cp >= 65280 && cp <= 65376 {
		return true
	}
	if cp >= 65504 && cp <= 65510 {
		return true
	}
	return cp >= 131072
}

// WrapUnits wraps a lyric line into segments of at most maxUnits half-width units.
func WrapUnits(text string, maxUnits int) []string {
	parts := []string{}
	if text == "" {
		return parts
	}
	if maxUnits < 4 {
		maxUnits = 4
	}
	cur := strings.Builder{}
	w := 0
	for _, r := range text {
		cw := 1
		if IsWideCp(int(r)) {
			cw = 2
		}
		if w+cw > maxUnits && cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
			w = 0
		}
		cur.WriteRune(r)
		w += cw
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

// LyricStage returns 0 (no hint), 1 (intro) or 2 (interlude).
func LyricStage(pos, curT, nextT float64, hasCur, hasNext bool) int {
	if !hasCur {
		if curT-pos > 1.5 {
			return 1
		}
		return 0
	}
	if !hasNext {
		return 0
	}
	if nextT-pos > 6.0 && pos-curT > 2.5 {
		return 2
	}
	return 0
}

// StripExt removes the extension after the last dot.
func StripExt(name string) string {
	if name == "" {
		return ""
	}
	dot := -1
	r := []rune(name)
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == '.' {
			dot = i
			break
		}
	}
	if dot <= 0 {
		return name
	}
	return string(r[:dot])
}

func lastSep(n string) int {
	r := []rune(n)
	sep := -1
	for i := 0; i+2 < len(r); i++ {
		if r[i] == ' ' && r[i+1] == '-' && r[i+2] == ' ' {
			sep = i
		}
	}
	return sep
}

// SplitArtist extracts the artist after the last " - ".
func SplitArtist(filename string) string {
	n := StripExt(filename)
	q := lastSep(n)
	if q <= 0 {
		return ""
	}
	r := []rune(n)
	if len(r)-q-3 <= 0 {
		return ""
	}
	return string(r[q+3:])
}

// SplitTitle extracts the title before the last " - ".
func SplitTitle(filename string) string {
	n := StripExt(filename)
	q := lastSep(n)
	if q <= 0 {
		return n
	}
	return string([]rune(n)[:q])
}
