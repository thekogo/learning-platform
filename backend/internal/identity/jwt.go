package identity

import (
	"context"
	"crypto"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
)

// Claims is the subset of a validated Agent token this platform cares about.
// Nothing outside this package sees the token itself.
type Claims struct {
	Subject  string
	Email    string
	ClientID string // present on Agent tokens issued through the OAuth flow
}

// A TokenVerifier validates an Agent's access token and extracts its claims.
// audience is the value the token must have been issued for; an empty audience
// skips the check, which is only appropriate before there is a live project.
type TokenVerifier interface {
	Verify(ctx context.Context, token, audience string) (Claims, error)
}

// JWTVerifier validates a Supabase-issued JWT against a JWKS endpoint.
//
// Supabase's OAuth server does not implement RFC 8707 resource indicators, so
// the audience check here is what binds a token to this resource server: a
// Custom Access Token Hook stamps `aud` with the MCP endpoint URL, and a token
// without it is refused (phase-0-findings, spike 1).
type JWTVerifier struct {
	keys   *KeySet
	issuer string
	// leeway tolerates small clock drift between us and the issuer.
	leeway time.Duration
}

// NewJWTVerifier returns a verifier reading keys from keys. issuer may be
// empty to skip the `iss` check.
func NewJWTVerifier(keys *KeySet, issuer string) *JWTVerifier {
	return &JWTVerifier{keys: keys, issuer: issuer, leeway: 60 * time.Second}
}

// Verify implements TokenVerifier.
func (v *JWTVerifier) Verify(ctx context.Context, token, audience string) (Claims, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{"RS256", "RS384", "RS512", "ES256", "ES384", "ES512"}),
		jwt.WithLeeway(v.leeway),
		jwt.WithExpirationRequired(),
	)

	var raw jwt.MapClaims
	_, err := parser.ParseWithClaims(token, &raw, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("token has no `kid` header, so the signing key cannot be selected")
		}
		var key crypto.PublicKey
		key, err := v.keys.Key(ctx, kid)
		if err != nil {
			return nil, err
		}
		return key, nil
	})
	if err != nil {
		return Claims{}, apierr.Unauthenticated("The bearer token is not valid: " + err.Error())
	}

	if v.issuer != "" {
		iss, _ := raw["iss"].(string)
		if iss != v.issuer {
			return Claims{}, apierr.Unauthenticated(fmt.Sprintf("The bearer token was issued by %q, which this server does not trust.", iss))
		}
	}
	if audience != "" && !hasAudience(raw["aud"], audience) {
		return Claims{}, apierr.Unauthenticated(fmt.Sprintf(
			"The bearer token was not issued for %q. An Agent's token must carry that value in `aud`; see the protected-resource document at /.well-known/oauth-protected-resource.",
			audience))
	}

	sub, _ := raw["sub"].(string)
	email, _ := raw["email"].(string)
	clientID, _ := raw["client_id"].(string)
	return Claims{Subject: sub, Email: email, ClientID: clientID}, nil
}

func hasAudience(claim any, want string) bool {
	switch v := claim.(type) {
	case string:
		return v == want
	case []string:
		return slices.Contains(v, want)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}
