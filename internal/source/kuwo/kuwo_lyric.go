package kuwo

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/tls"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/lichenxin/lemusic/internal/source/httpx"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const (
	lyricKey     = "yeelion"
	lyricURL     = "http://newlyric.kuwo.cn/newlyric.lrc?"
	lyricReferer = "http://www.kuwo.cn/"
	lyricUA      = ua
)

var lyricHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
}

// LyricParams builds the encrypted query string for the standard LRC endpoint.
func LyricParams(songID string) string {
	return encryptParams(paramBase(songID))
}

// LyricParamsLrcx builds the encrypted query string with &lrcx=1.
func LyricParamsLrcx(songID string) string {
	return encryptParams(paramBase(songID) + "&lrcx=1")
}

func paramBase(songID string) string {
	return "user=12345,web,web,web&requester=localhost&req=1&rid=MUSIC_" + songID
}

func encryptParams(plain string) string {
	key := []byte(lyricKey)
	data := []byte(plain)
	mixed := make([]byte, len(data))
	for i := range data {
		mixed[i] = data[i] ^ key[i%len(key)]
	}
	return strings.ReplaceAll(base64.StdEncoding.EncodeToString(mixed), "+", "%2B")
}

func decodeGB18030(b []byte) string {
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(b)
	if err != nil {
		return ""
	}
	return string(out)
}

func inflateRaw(data []byte) ([]byte, bool) {
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		return nil, false
	}
	return out, true
}

func parseLyricEnvelope(raw string) ([]byte, bool) {
	n := len(raw)
	if n < 16 {
		return nil, false
	}
	if raw[:10] != "tp=content" {
		return nil, false
	}
	idx := strings.Index(raw, "\r\n\r\n")
	skip := 4
	if idx < 0 {
		idx = strings.Index(raw, "\n\n")
		skip = 2
	}
	if idx < 0 {
		return nil, false
	}
	start := idx + skip
	if start+2 >= n {
		return nil, false
	}
	zbody := raw[start:]
	cmf := int(zbody[0])
	if cmf&0x0F != 8 {
		return nil, false
	}
	inflated, ok := inflateRaw([]byte(zbody[2:]))
	if !ok {
		return nil, false
	}
	return inflated, true
}

// DecodeLyricBody decodes a newlyric response body (zlib + GB18030) into LRC text.
func DecodeLyricBody(raw string) string {
	inflated, ok := parseLyricEnvelope(raw)
	if !ok {
		return ""
	}
	return decodeGB18030(inflated)
}

func fetchLyricAPI(target string) []byte {
	headers := map[string]string{
		"User-Agent": lyricUA,
		"Referer":    lyricReferer,
	}
	body, status, err := httpx.DoBytes(context.Background(), lyricHTTPClient, http.MethodGet, target, headers, "")
	if err != nil || !httpx.OK(status) {
		return nil
	}
	return body
}

// FetchLyric fetches the standard LRC text for songID; failure -> "".
func FetchLyric(songID string) string {
	if songID == "" {
		return ""
	}
	body := fetchLyricAPI(lyricURL + LyricParams(songID))
	if body == nil {
		return ""
	}
	return DecodeLyricBody(string(body))
}

// DecodeLrcxInner decodes the inner base64+xor+GB18030 payload of a lrcx response.
func DecodeLrcxInner(inner string) string {
	if inner == "" {
		return ""
	}
	trimmed := strings.TrimSpace(inner)
	bin, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		bin, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return ""
		}
	}
	if len(bin) == 0 {
		return ""
	}
	key := []byte(lyricKey)
	out := make([]byte, len(bin))
	for i := range bin {
		out[i] = bin[i] ^ key[i%len(key)]
	}
	txt := decodeGB18030(out)
	if !looksLikeLyric(txt) {
		return ""
	}
	return txt
}

func looksLikeLyric(t string) bool {
	if t == "" {
		return false
	}
	if strings.Index(t, "[0") < 0 {
		return false
	}
	if strings.Index(t, "<") < 0 {
		return false
	}
	return true
}

func unzlib(raw string) string {
	inflated, ok := parseLyricEnvelope(raw)
	if !ok {
		return ""
	}
	return string(inflated)
}

// FetchLyricLrcx fetches the word-timed lrcx lyrics; failure -> "".
func FetchLyricLrcx(songID string) string {
	if songID == "" {
		return ""
	}
	body := fetchLyricAPI(lyricURL + LyricParamsLrcx(songID))
	if body == nil {
		return ""
	}
	inner := unzlib(string(body))
	if inner == "" {
		return ""
	}
	return DecodeLrcxInner(inner)
}

// LrcPath replaces the last extension of audiopath with ".lrc".
func LrcPath(audiopath string) string {
	for i := len(audiopath) - 1; i >= 0; i-- {
		switch audiopath[i] {
		case '.':
			return audiopath[:i] + ".lrc"
		case '\\', '/':
			return audiopath + ".lrc"
		}
	}
	return audiopath + ".lrc"
}

// FilterLrcx keeps original or translated lines according to mode.
func FilterLrcx(text, mode string) string {
	if text == "" {
		return text
	}
	if mode != "orig" && mode != "trans" {
		return text
	}
	keep := []string{}
	hasTrans := false
	for _, ln := range splitLines(text) {
		if ln == "" {
			continue
		}
		tr := isTransLine(ln)
		if tr {
			hasTrans = true
		}
		if mode == "orig" && !tr {
			keep = append(keep, ln)
		} else if mode == "trans" && tr {
			keep = append(keep, stripAngle(ln))
		}
	}
	if mode == "trans" && !hasTrans {
		return text
	}
	if mode == "trans" && len(keep) == 0 {
		return text
	}
	var out strings.Builder
	for _, k := range keep {
		out.WriteString(k)
		out.WriteString("\r\n")
	}
	return out.String()
}

func isTransLine(ln string) bool {
	b := strings.Index(ln, "]")
	if b < 0 {
		return false
	}
	rest := strings.TrimSpace(ln[b+1:])
	return strings.HasPrefix(rest, "<0,0>")
}

func stripAngle(s string) string {
	var out strings.Builder
	cps := []rune(s)
	for i := 0; i < len(cps); {
		if cps[i] == '<' {
			j := i + 1
			for j < len(cps) && cps[j] != '>' {
				j++
			}
			i = j + 1
		} else {
			out.WriteRune(cps[i])
			i++
		}
	}
	return strings.TrimSpace(out.String())
}

// StripTagsText removes all <...> word-timing tags line by line.
func StripTagsText(text string) string {
	var out strings.Builder
	for _, ln := range splitLines(text) {
		if ln == "" {
			continue
		}
		out.WriteString(stripAngle(ln))
		out.WriteString("\r\n")
	}
	return out.String()
}

// SaveLyric fetches and writes lyrics in "both" mode.
func SaveLyric(songID, targetPath string) (int, error) {
	return SaveLyricMode(songID, targetPath, "both")
}

// SaveLyricMode fetches lyrics with the given mode and writes the .lrc (plus .lrcx sidecar).
func SaveLyricMode(songID, targetPath, mode string) (int, error) {
	raw := FetchLyricLrcx(songID)
	wordy := raw != ""
	text := raw
	if text == "" {
		text = FetchLyric(songID)
	}
	if text == "" {
		return 0, nil
	}
	filtered := FilterLrcx(text, mode)
	clean := StripTagsText(filtered)
	if clean == "" {
		return 0, nil
	}
	if err := os.WriteFile(targetPath, []byte(clean), 0644); err != nil {
		return 0, err
	}
	if wordy && mode != "trans" && strings.Contains(filtered, "<") && filtered != clean {
		side := sidecarPath(targetPath)
		_ = os.WriteFile(side, []byte(filtered), 0644)
	}
	return len(clean), nil
}

func sidecarPath(targetPath string) string {
	if strings.HasSuffix(targetPath, ".lrc") {
		return targetPath[:len(targetPath)-4] + ".lrcx"
	}
	return targetPath + ".lrcx"
}
