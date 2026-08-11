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

// RecoveryClaims is the subset of a password-recovery token this platform
// reads. It is a separate type from Claims because it is a separate kind of
// token: one the identity provider mailed to a person, carrying the ordinary
// user audience, not the resource-server audience an Agent's token carries.
type RecoveryClaims struct {
	Subject string
	Email   string
	// AMR names the methods the provider says authenticated this token — `otp`
	// for a token minted from an email link. It is the whole difference between
	// a recovery token and the access token of somebody merely signed in.
	AMR []string
}

// A TokenVerifier validates a JWT the identity provider signed, against the
// same JWKS in both cases. There are two kinds and they are deliberately not
// interchangeable:
//
//   - Verify reads an Agent's OAuth access token. audience is the value the
//     token must have been issued for; an empty audience skips the check, which
//     is only appropriate before there is a live project.
//   - VerifyRecovery reads the token behind a password-reset email link.
type TokenVerifier interface {
	Verify(ctx context.Context, token, audience string) (Claims, error)
	VerifyRecovery(ctx context.Context, token string) (RecoveryClaims, error)
}

// RecoveryAudience is the `aud` Supabase stamps on a token issued to a person
// rather than to a resource server. It is measured from a live recovery link.
//
// The Agent audience is the MCP endpoint URL and is checked by Verify; the two
// checks must never be swapped, because accepting the Agent audience here would
// let an Agent's token change a Learner's password, and accepting this one
// there would let any signed-in user's token reach the MCP endpoint.
const RecoveryAudience = "authenticated"

// recoveryMethod is the `amr` entry that means "this token came from a link in
// an email", which is the only reason to trust it to set a password without
// asking for the old one.
const recoveryMethod = "otp"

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

// parse checks the two things every token this server trusts must satisfy —
// the signature against JWKS, and the issuer — and returns the raw claims. It
// says nothing about what the token is *for*: that is the caller's business,
// and it is what keeps an Agent token and a recovery token apart.
func (v *JWTVerifier) parse(ctx context.Context, token string) (jwt.MapClaims, error) {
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
		return nil, apierr.Unauthenticated("The bearer token is not valid: " + err.Error())
	}

	if v.issuer != "" {
		iss, _ := raw["iss"].(string)
		if iss != v.issuer {
			return nil, apierr.Unauthenticated(fmt.Sprintf("The bearer token was issued by %q, which this server does not trust.", iss))
		}
	}
	return raw, nil
}

// Verify implements TokenVerifier.
func (v *JWTVerifier) Verify(ctx context.Context, token, audience string) (Claims, error) {
	raw, err := v.parse(ctx, token)
	if err != nil {
		return Claims{}, err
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

// VerifyRecovery implements TokenVerifier for the token a password-reset email
// puts in the browser's URL fragment.
//
// Two claims carry the whole weight here. `aud` must be the user audience, so
// that an Agent's resource-server token cannot be spent on a password; and
// `amr` must record an `otp`, so that the access token of somebody who merely
// signed in with a password cannot be either. Without the second check, anyone
// holding a live session token — including one lifted from a machine the
// Learner walked away from — could set a new password without knowing the old.
func (v *JWTVerifier) VerifyRecovery(ctx context.Context, token string) (RecoveryClaims, error) {
	raw, err := v.parse(ctx, token)
	if err != nil {
		return RecoveryClaims{}, err
	}

	if !hasAudience(raw["aud"], RecoveryAudience) {
		return RecoveryClaims{}, apierr.Unauthenticated(fmt.Sprintf(
			"That token is not a password-reset token: its `aud` is not %q. Open the link in the reset email again.",
			RecoveryAudience))
	}
	methods := amrMethods(raw["amr"])
	if !slices.Contains(methods, recoveryMethod) {
		return RecoveryClaims{}, apierr.Unauthenticated(
			"That token did not come from a password-reset email, so it cannot set a password. Ask for a reset link and use the one it sends.")
	}

	sub, _ := raw["sub"].(string)
	email, _ := raw["email"].(string)
	return RecoveryClaims{Subject: sub, Email: email, AMR: methods}, nil
}

// amrMethods reads RFC 8176's `amr`. Supabase writes it as objects carrying a
// method and a timestamp; the registered form is a list of plain strings, and
// both are read so that a provider change of shape is not a change of meaning.
// Anything else yields nothing, which fails the check rather than passing it.
func amrMethods(claim any) []string {
	items, ok := claim.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		switch entry := item.(type) {
		case string:
			out = append(out, entry)
		case map[string]any:
			if method, ok := entry["method"].(string); ok {
				out = append(out, method)
			}
		}
	}
	return out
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
