package qq

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lichenxin/lemusic/internal/source/httpx"
)

const (
	secret        = "ZdJqM15EeO2zWc08"
	appKey        = "0AND0HD6FE4HY80F"
	proxyURL      = "https://api.tencentmusic.com/tme/trpc/proxy"
	proxyAppID    = "qimei_qq_android"
	proxySignSalt = "qimei_qq_androidpzAuCmaFAaFaHrdakPjLIEqKrGnSOOvH"
	appVersion    = "13.2.5.8"
	randChars     = "adbcdef1234567890"
	modulusHex    = "c4231830a2eb5fc2827170641e79d80fec51bda9a22e4b4ab37d1f205a4ae44d928cda25879f66a3429051663312a127faf8a246bdaaf63918417e90d7c95b5908aa6a2d0f852e4a6770294a548ac1c2fe8f1f252fb826f4ac86ab9a00e7ce47d002a56e7c4b51eb889acc60ca6adbc9f72e81f4d31b1dd7464805264530ab1d"
	pubExp        = 65537
)

const FallbackQ36 = "6c9d3cd110abca9b16311cee10001e717614"

func randInt(min, max int) int {
	if max <= min {
		return min
	}
	return min + rand.Intn(max-min+1)
}

func randString(n int, alphabet string) string {
	if n <= 0 || alphabet == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		b.WriteByte(alphabet[rand.Intn(len(alphabet))])
	}
	return b.String()
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// rsaPKCS1 encrypts msg with RSA PKCS#1 v1.5 padding using the QQ public key.
// Returns a 256-char lowercase hex string, or "" when the message is too long.
func rsaPKCS1(msg string) string {
	m := []byte(msg)
	psLen := 128 - 3 - len(m)
	if psLen < 8 {
		return ""
	}
	em := make([]byte, 0, 128)
	em = append(em, 0, 2)
	for i := 0; i < psLen; i++ {
		em = append(em, byte(randInt(1, 255)))
	}
	em = append(em, 0)
	em = append(em, m...)
	mod, ok := new(big.Int).SetString(modulusHex, 16)
	if !ok {
		return ""
	}
	v := new(big.Int).SetBytes(em)
	out := new(big.Int).Exp(v, big.NewInt(pubExp), mod)
	h := out.Text(16)
	if len(h) < 256 {
		h = strings.Repeat("0", 256-len(h)) + h
	}
	return h
}

// aesB64 encrypts text with AES-128-CBC (PKCS7), using key as both key and IV.
func aesB64(text, key string) string {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return ""
	}
	pad := aes.BlockSize - len(text)%aes.BlockSize
	data := make([]byte, 0, len(text)+pad)
	data = append(data, text...)
	for i := 0; i < pad; i++ {
		data = append(data, byte(pad))
	}
	ct := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, []byte(key)).CryptBlocks(ct, data)
	return base64.StdEncoding.EncodeToString(ct)
}

func randomIMEI() string {
	var head strings.Builder
	head.Grow(15)
	for i := 0; i < 14; i++ {
		head.WriteByte(byte('0' + randInt(0, 9)))
	}
	s := head.String()
	sum := 0
	for i := 0; i < len(s); i++ {
		d := int(s[i] - '0')
		if i%2 == 0 {
			t := d * 2
			sum += t/10 + t%10
		} else {
			sum += d
		}
	}
	return s + strconv.Itoa(sum*9%10)
}

func isBeaconTimeIndex(i int) bool {
	switch i {
	case 1, 2, 13, 14, 17, 18, 21, 22, 25, 26, 29, 30, 33, 34, 37, 38:
		return true
	}
	return false
}

func randomBeacon() string {
	stamp := "2026-10-01"
	r1 := strconv.Itoa(randInt(100000, 999999))
	r2 := strconv.Itoa(randInt(100000000, 999999999))
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		switch {
		case isBeaconTimeIndex(i):
			b.WriteString("k" + strconv.Itoa(i) + ":" + stamp + r1 + "." + r2)
		case i == 3:
			b.WriteString("k3:0000000000000000")
		case i == 4:
			b.WriteString("k4:" + randString(16, "123456789abcdef"))
		default:
			b.WriteString("k" + strconv.Itoa(i) + ":" + strconv.Itoa(randInt(0, 9999)))
		}
		b.WriteByte(';')
	}
	return b.String()
}

func payloadJSON() string {
	androidID := hex.EncodeToString([]byte(randString(8, "0123456789abcdef")))
	reserved := `{"harmony":"0","oz":"UhYmelwouA+V2nPWbOvLTgN2/m8jwGB+yUB5v9tysQg=","oo":"Xecjt+9S1+f8Pz2VLSxgpw==","kelong":"0","uptimes":"2026-10-08 12:00:00","clone":"0","containe":"","multiUser":"0","bod":"Xiaomi","dv":"sagit","firstLevel":"","manufact":"Xiaomi","name":"MI 6","host":"se.infra","kernel":"Linux 5.4.0-54-generic"}`
	var b strings.Builder
	b.WriteString("{")
	b.WriteString(`"androidId":"` + androidID + `",`)
	b.WriteString(`"platformId":1,`)
	b.WriteString(`"appKey":"` + appKey + `",`)
	b.WriteString(`"appVersion":"` + appVersion + `",`)
	b.WriteString(`"beaconIdSrc":"` + randomBeacon() + `",`)
	b.WriteString(`"brand":"Xiaomi",`)
	b.WriteString(`"channelId":"10003505",`)
	b.WriteString(`"cid":"",`)
	b.WriteString(`"imei":"` + randomIMEI() + `",`)
	b.WriteString(`"imsi":"",`)
	b.WriteString(`"mac":"",`)
	b.WriteString(`"model":"MI 6",`)
	b.WriteString(`"networkType":"unknown",`)
	b.WriteString(`"oaid":"",`)
	b.WriteString(`"osVersion":"Android 10,level 29",`)
	b.WriteString(`"qimei":"",`)
	b.WriteString(`"qimei36":"",`)
	b.WriteString(`"sdkVersion":"1.2.13.6",`)
	b.WriteString(`"targetSdkVersion":"33",`)
	b.WriteString(`"audit":"",`)
	b.WriteString(`"userId":"{}",`)
	b.WriteString(`"packageId":"com.tencent.qqmusic",`)
	b.WriteString(`"deviceType":"Phone",`)
	b.WriteString(`"sdkName":"",`)
	b.WriteString(`"reserved":` + quoteJSON(reserved))
	b.WriteString("}")
	return b.String()
}

func makeSign(key, params string, ts int64, nonce, extra string) string {
	return md5Hex(key + params + strconv.FormatInt(ts*1000, 10) + nonce + secret + extra)
}

func makeHeaderSign(ts int64) string {
	return md5Hex(proxyAppID + proxySignSalt + strconv.FormatInt(ts, 10))
}

func parseQIMEIResponse(body string) string {
	root := decodeJSONMap(body)
	if root == nil {
		return ""
	}
	inner := getStr(root, "data", "")
	if inner == "" {
		return ""
	}
	mid := decodeJSONMap(inner)
	if mid == nil {
		return ""
	}
	if d := getObj(mid, "data"); d != nil {
		return getStr(d, "q36", "")
	}
	return getStr(mid, "q36", "")
}

// RegisterQIMEI registers a QQ device fingerprint and returns QIMEI36.
// Failure returns "" so callers can fall back to FallbackQ36.
func RegisterQIMEI(ctx context.Context) string {
	q, _ := registerQIMEIWithAuth(ctx)
	return q
}

// registerQIMEIWithAuth returns the q36 and whether the server explicitly
// rejected the request authentication/signature.
func registerQIMEIWithAuth(ctx context.Context) (string, bool) {
	cryptKey := randString(16, randChars)
	nonce := randString(16, randChars)
	ts := time.Now().Unix()
	rsah := rsaPKCS1(cryptKey)
	if rsah == "" {
		return "", false
	}
	rawKey, err := hex.DecodeString(rsah)
	if err != nil {
		return "", false
	}
	key := base64.StdEncoding.EncodeToString(rawKey)
	params := aesB64(payloadJSON(), cryptKey)
	extra := `{"appKey":"` + appKey + `"}`
	sign := makeSign(key, params, ts, nonce, extra)
	hsign := makeHeaderSign(ts)
	tsStr := strconv.FormatInt(ts, 10)
	headers := map[string]string{
		"Host":         "api.tencentmusic.com",
		"method":       "GetQimei",
		"service":      "trpc.tme_datasvr.qimeiproxy.QimeiProxy",
		"appid":        proxyAppID,
		"sign":         hsign,
		"user-agent":   "QQMusic",
		"timestamp":    tsStr,
		"Content-Type": "application/json",
	}
	body := `{"app":0,"os":1,"qimeiParams":{"key":"` + key + `","params":"` + params + `","time":"` + tsStr + `","nonce":"` + nonce + `","sign":"` + sign + `","extra":` + quoteJSON(extra) + `}}`
	respBody, status, err := httpx.DoText(ctx, nil, http.MethodPost, proxyURL, headers, body)
	if err != nil || !httpx.OK(status) {
		return "", false
	}
	if root := decodeJSONMap(respBody); root != nil {
		if _, hasCode := root["code"]; hasCode && getInt(root, "code", 0) != 0 {
			return "", true
		}
	}
	return parseQIMEIResponse(respBody), false
}
