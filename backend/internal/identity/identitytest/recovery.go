package identitytest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// A Recovery stands in for the identity provider's signing key and its JWKS
// endpoint, so that the password-reset path can be exercised against tokens
// that are shaped like the real ones rather than against a fake verifier.
//
// The shape is measured, not guessed: a live Supabase recovery token is ES256
// signed by the project JWKS, carries `aud: "authenticated"` — not the
// resource-server audience an Agent's token carries — and records `amr` as
// objects with a `method` and a `timestamp`. Everything that makes a reset
// token a reset token is in Claims below, in one place, so a test that wants an
// impostor can start from the genuine article and change one thing.
//
// It panics rather than returning errors: it is only ever used from tests, and
// a signing key that will not generate is not a condition worth threading.
type Recovery struct {
	// Issuer is the `iss` the tokens carry.
	Issuer string
	// KID is the key id in the published key set and in every token header.
	KID string

	key    *ecdsa.PrivateKey
	server *httptest.Server
}

// NewRecovery starts a JWKS endpoint publishing one freshly generated EC key.
func NewRecovery(issuer string) *Recovery {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic("identitytest: generating a signing key: " + err.Error())
	}
	r := &Recovery{Issuer: issuer, KID: "recovery-key", key: key}
	doc := map[string]any{"keys": []map[string]string{{
		"kty": "EC",
		"kid": r.KID,
		"use": "sig",
		"alg": "ES256",
		"crv": "P-256",
		"x":   base64.RawURLEncoding.EncodeToString(key.X.Bytes()),
		"y":   base64.RawURLEncoding.EncodeToString(key.Y.Bytes()),
	}}}
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	}))
	return r
}

// Close shuts the JWKS endpoint down.
func (r *Recovery) Close() { r.server.Close() }

// JWKSURL is where the key set is published.
func (r *Recovery) JWKSURL() string { return r.server.URL }

// Claims is the claim set of a live recovery token for email: the `sub` this
// package's fake Provider gives that account, the user audience, and an `amr`
// saying the token came from a one-time link in an email.
func (r *Recovery) Claims(email string) jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"sub":   Subject(email),
		"email": email,
		"aud":   "authenticated",
		"iss":   r.Issuer,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
		"amr":   []any{map[string]any{"method": "otp", "timestamp": now.Unix()}},
	}
}

// Sign signs any claim set with the published key.
func (r *Recovery) Sign(claims jwt.MapClaims) string {
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	tok.Header["kid"] = r.KID
	signed, err := tok.SignedString(r.key)
	if err != nil {
		panic("identitytest: signing a token: " + err.Error())
	}
	return signed
}

// Token mints a recovery token for email and tells the fake Provider to honour
// it, which is what mailing a reset link amounts to.
func (r *Recovery) Token(p *Provider, email string) string {
	token := r.Sign(r.Claims(email))
	p.IssueRecoveryToken(token, email)
	return token
}
