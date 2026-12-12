package netease

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The weapi is what the website itself calls. Songs put in playlists through
// the desktop client's eapi were answered with 200, and gone a day later
// (#161); the same songs put there through the weapi stayed.

// weapiPost calls path (as "/api/song/like") through the weapi with data, in
// the listener's session, and decodes the JSON it answers into out, whichever
// code that has.
func weapiPost(path string, data map[string]any, out any) error {
	csrf := ""
	for _, c := range httpClient.Jar.Cookies(siteURL) {
		if c.Name == "__csrf" {
			csrf = c.Value
		}
	}
	data["csrf_token"] = csrf
	form, err := weapiForm(data)
	if err != nil {
		return err
	}
	u := apiBase + "/weapi/" + strings.TrimPrefix(path, "/api/") + "?" + url.Values{"csrf_token": {csrf}}.Encode()
	req, err := http.NewRequest("POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	req.Header.Set("Origin", apiBase)
	start := time.Now()
	res, err := httpClient.Do(req)
	if err != nil {
		diagReply("WEAPI", path, start, nil, nil, err)
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		diagReply("WEAPI", path, start, nil, nil, err)
		return err
	}
	var status apiError
	if err := json.Unmarshal(body, &status); err != nil {
		diagReply("WEAPI", path, start, res, nil, fmt.Errorf("http %d, not JSON: %q", res.StatusCode, diagPrefix(body)))
		return fmt.Errorf("netease: %s: %w", path, err)
	}
	diagReply("WEAPI", path, start, res, &status, nil)
	return json.Unmarshal(body, out)
}

// weapiForm encrypts data as the weapi expects it.
func weapiForm(data map[string]any) (url.Values, error) {
	plain, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	key := make([]byte, 16)
	for i := range key {
		n, err := rand.Int(rand.Reader, big.NewInt(62))
		if err != nil {
			return nil, err
		}
		key[i] = alphabet[n.Int64()]
	}
	return weapiFormKey(plain, key)
}

func weapiFormKey(plain, key []byte) (url.Values, error) {
	encrypt := func(text, key []byte) (string, error) {
		block, err := aes.NewCipher(key)
		if err != nil {
			return "", err
		}
		pad := aes.BlockSize - len(text)%aes.BlockSize
		padded := append(append([]byte(nil), text...), make([]byte, pad)...)
		for i := len(text); i < len(padded); i++ {
			padded[i] = byte(pad)
		}
		cipher.NewCBCEncrypter(block, []byte("0102030405060708")).CryptBlocks(padded, padded)
		return base64.StdEncoding.EncodeToString(padded), nil
	}
	first, err := encrypt(plain, []byte("0CoJUm6Qyw8W8jud"))
	if err != nil {
		return nil, err
	}
	params, err := encrypt([]byte(first), key)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode([]byte(weapiPublicKey))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey := pub.(*rsa.PublicKey)
	reversed := append([]byte(nil), key...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	n := new(big.Int).Exp(new(big.Int).SetBytes(reversed), big.NewInt(int64(rsaKey.E)), rsaKey.N)
	return url.Values{"params": {params}, "encSecKey": {fmt.Sprintf("%0256x", n)}}, nil
}

const weapiPublicKey = `-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDgtQn2JZ34ZC28NWYpAUd98iZ37BUrX/aKzmFbt7clFSs6sXqHauqKWqdtLkF2KexO40H1YTX8z2lSg
BBOAxLsvaklV8k4cBFK9snQXE9/DDaFt6Rr7iVZMldczhC0JNgTz+SHXT6CBHuX3e9SdB1Ua44oncaTWz7OBGLbCiK45wIDAQAB
-----END PUBLIC KEY-----`
