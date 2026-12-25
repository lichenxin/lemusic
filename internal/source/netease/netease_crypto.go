package netease

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"math/big"
	"strings"
)

const (
	iv         = "0102030405060708"
	keyOne     = "0CoJUm6Qyw8W8jud"
	keyTwo     = "xYz9Kq2LmN8pR4sT"
	pubExp     = 65537
	modulusHex = "e0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda92557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
)

// Reverse reverses s by rune.
func Reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// AESOnce runs one round of AES-128-CBC with PKCS7 padding and base64 encodes the result.
func AESOnce(text, key string) string {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return ""
	}
	bs := block.BlockSize()
	plain := []byte(text)
	pad := bs - len(plain)%bs
	padded := make([]byte, len(plain)+pad)
	copy(padded, plain)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(pad)
	}
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(iv)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out)
}

// WeapiParams encrypts a plaintext JSON body with the two AES rounds.
func WeapiParams(jsonStr string) string {
	return AESOnce(AESOnce(jsonStr, keyOne), keyTwo)
}

// RSAEncrypt reverses the key, treats its bytes as a big-endian integer and
// computes key^65537 mod modulus, returning 256 lowercase hex characters.
func RSAEncrypt(key string) string {
	m := new(big.Int).SetBytes([]byte(Reverse(key)))
	n, ok := new(big.Int).SetString(modulusHex, 16)
	if !ok {
		return ""
	}
	c := new(big.Int).Exp(m, big.NewInt(pubExp), n)
	hexed := c.Text(16)
	if len(hexed) < 256 {
		hexed = strings.Repeat("0", 256-len(hexed)) + hexed
	}
	return hexed
}

func urlsafeB64(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '+':
			out.WriteString("%2B")
		case '/':
			out.WriteString("%2F")
		case '=':
			out.WriteString("%3D")
		default:
			out.WriteByte(s[i])
		}
	}
	return out.String()
}

// WeapiBody builds the POST form body "params=...&encSecKey=...".
func WeapiBody(jsonStr string) string {
	return "params=" + urlsafeB64(WeapiParams(jsonStr)) + "&encSecKey=" + RSAEncrypt(keyTwo)
}

// SecretKey returns the weapi secret key.
func SecretKey() string { return keyTwo }
