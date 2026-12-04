package remittance

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"strings"
)

// UserSignature computes the X-SIGNATURE of a request a signed-in user
// sends through the backoffice BFF, to core-api or directly to
// remittance-core:
//
//	base64(HMAC-SHA512(secretKey, METHOD:path:token:sha256hex(compact body):timestamp))
//
// secretKey is the session's secret key string as is (not base64-decoded),
// token the raw JWT, path the request path without query. A multipart body
// is hashed as "". This is the recipe of core-api's VerifyServiceSignature
// and of the backoffice's serviceSignature; both sides must call this
// function so they cannot drift. The timestamp age is not checked here.
func UserSignature(secretKey, method, path, token string, body []byte, contentType, timestamp string) (string, error) {
	var bodyHash string
	if !strings.HasPrefix(contentType, "multipart/form-data") {
		h, err := hashBody(body)
		if err != nil {
			return "", err
		}
		bodyHash = h
	}
	mac := hmac.New(sha512.New, []byte(secretKey))
	mac.Write([]byte(method + ":" + path + ":" + token + ":" + bodyHash + ":" + timestamp))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// VerifyUserSignature checks sig against UserSignature in constant time.
// It returns ErrInvalidSignature on a mismatch, or the body's JSON error.
func VerifyUserSignature(secretKey, method, path, token string, body []byte, contentType, timestamp, sig string) error {
	want, err := UserSignature(secretKey, method, path, token, body, contentType, timestamp)
	if err != nil {
		return err
	}
	if !hmac.Equal([]byte(want), []byte(sig)) {
		return ErrInvalidSignature
	}
	return nil
}
