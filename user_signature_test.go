package remittance

import (
	"errors"
	"testing"
)

// Vectors from the backoffice serviceSignature function
// (backoffice src/utils/signature/index.ts); core-api's
// VerifyServiceSignature accepts the JSON one as well.
func TestVerifyUserSignature(t *testing.T) {
	const (
		secret = "c2VjcmV0LWxva2Fs"
		token  = "token-abc"
		ts     = "2026-12-03T16:00:00+07:00"
		body   = `{"page":1,"requesterData":{"userUuid":"u1"}}`
		sigJS  = "iTV2Z0KktGK2BoGH3z2dQFlOu5eKMwz4eNydrAuiFCYlPuuvTMIIXTGVt11XkPEPSD+/ge0cnEjrGHCywDHHyw=="
		sigMP  = "gHCrvtVidq36dbHyJSli1/ueypklpkockhoy6hdwDo8GCTYfCqf+/mMIvFz9y2n0Q5AL51qTOFNqGkXCfkd9TA=="
	)
	for _, tc := range []struct {
		name, path, contentType, body, sig string
		want                               error
	}{
		{"backoffice JSON", "/v1.0/transactions/list", "application/json", body, sigJS, nil},
		{"whitespace is compacted", "/v1.0/transactions/list", "application/json", "{ \"page\": 1,\n \"requesterData\": {\"userUuid\": \"u1\"} }", sigJS, nil},
		{"multipart hashes empty", "/v1.0/supporting-documents", "multipart/form-data; boundary=x", "--x\r\nfile\r\n--x--", sigMP, nil},
		{"tampered body", "/v1.0/transactions/list", "application/json", `{"page":2,"requesterData":{"userUuid":"u1"}}`, sigJS, ErrInvalidSignature},
		{"other path", "/v1.0/transactions/detail", "application/json", body, sigJS, ErrInvalidSignature},
		{"missing signature", "/v1.0/transactions/list", "application/json", body, "", ErrInvalidSignature},
	} {
		err := VerifyUserSignature(secret, "POST", tc.path, token, []byte(tc.body), tc.contentType, ts, tc.sig)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	if err := VerifyUserSignature(secret, "POST", "/x", token, []byte("{bad"), "application/json", ts, sigJS); err == nil || errors.Is(err, ErrInvalidSignature) {
		t.Errorf("invalid JSON: err = %v, want a JSON error", err)
	}
}
