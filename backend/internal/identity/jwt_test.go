package identity_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/identity/identitytest"
)

const (
	testKID      = "test-key"
	testIssuer   = "https://project.supabase.co/auth/v1"
	testResource = "https://api.example.com/mcp"
)

// jwksServer publishes one RSA key, the way Supabase's JWKS endpoint does.
func jwksServer(t *testing.T, key *rsa.PrivateKey) *httptest.Server {
	t.Helper()
	doc := map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"kid": testKID,
		"use": "sig",
		"alg": "RS256",
		"n":   base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString([]byte{0x01, 0x00, 0x01}),
	}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func signToken(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims, kid string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatalf("signing token: %v", err)
	}
	return signed
}

func agentClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"sub":       "supabase-user-1",
		"email":     "learner@example.com",
		"aud":       testResource,
		"iss":       testIssuer,
		"exp":       time.Now().Add(time.Hour).Unix(),
		"client_id": "agent-client",
	}
}

func newAgentAuth(t *testing.T, key *rsa.PrivateKey, jwksURL string) (*identity.Authenticator, *identitytest.Directory) {
	t.Helper()
	verifier := identity.NewJWTVerifier(identity.NewKeySet(jwksURL, nil), testIssuer)
	dir := identitytest.NewDirectory()
	auth := identity.NewAuthenticator(verifier, identitytest.NewProvider(), dir, identitytest.NewSessions(),
		identity.Options{MCPAudience: testResource})
	return auth, dir
}

// TestAgentTokenAudienceIsEnforced is the check that stands in for RFC 8707,
// which Supabase does not implement: a Custom Access Token Hook stamps `aud`
// with our MCP endpoint, and a token without it is not for us.
func TestAgentTokenAudienceIsEnforced(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := jwksServer(t, key)

	tests := []struct {
		name    string
		mutate  func(jwt.MapClaims)
		accept  bool
		message string
	}{
		{"a token stamped with our resource is accepted", func(jwt.MapClaims) {}, true, ""},
		{"a token for another resource server is refused", func(c jwt.MapClaims) {
			c["aud"] = "https://someone-else.example.com/mcp"
		}, false, "was not issued for"},
		{"a token with no aud at all is refused", func(c jwt.MapClaims) {
			delete(c, "aud")
		}, false, "was not issued for"},
		{"a token with an empty aud is refused", func(c jwt.MapClaims) {
			c["aud"] = ""
		}, false, "was not issued for"},
		{"an aud array containing our resource is accepted", func(c jwt.MapClaims) {
			c["aud"] = []string{"other", testResource}
		}, true, ""},
		{"an aud array without our resource is refused", func(c jwt.MapClaims) {
			c["aud"] = []string{"other", "another"}
		}, false, "was not issued for"},
		{"a token from another issuer is refused", func(c jwt.MapClaims) {
			c["iss"] = "https://evil.example.com"
		}, false, "issued by"},
		{"an expired token is refused", func(c jwt.MapClaims) {
			c["exp"] = time.Now().Add(-2 * time.Hour).Unix()
		}, false, "not valid"},
		{"a token with no expiry is refused", func(c jwt.MapClaims) {
			delete(c, "exp")
		}, false, "not valid"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			auth, _ := newAgentAuth(t, key, jwks.URL)

			claims := agentClaims()
			tc.mutate(claims)
			token := signToken(t, key, claims, testKID)

			caller, err := auth.AuthenticateAgent(context.Background(), "Bearer "+token)
			if tc.accept {
				if err != nil {
					t.Fatalf("expected the token to be accepted, got %v", err)
				}
				if !caller.ViaAgent {
					t.Error("a token on the MCP path is an Agent")
				}
				if caller.Learner.ID == "" {
					t.Error("the token should have resolved to a Learner")
				}
				return
			}
			if err == nil {
				t.Fatal("expected the token to be refused")
			}
			e := apierr.From(err)
			if e.Status != http.StatusUnauthorized {
				t.Fatalf("expected 401, got %d (%s)", e.Status, e.Message)
			}
			if tc.message != "" && !strings.Contains(e.Message, tc.message) {
				t.Errorf("expected the message to mention %q, got %q", tc.message, e.Message)
			}
		})
	}
}

func TestAgentTokenSignatureIsChecked(t *testing.T) {
	t.Parallel()

	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := jwksServer(t, key)
	auth, _ := newAgentAuth(t, key, jwks.URL)

	tests := []struct {
		name  string
		token func() string
	}{
		{"a token signed by another key", func() string { return signToken(t, other, agentClaims(), testKID) }},
		{"a token naming an unknown key id", func() string { return signToken(t, key, agentClaims(), "who-knows") }},
		{"a token with no key id", func() string {
			tok := jwt.NewWithClaims(jwt.SigningMethodRS256, agentClaims())
			signed, _ := tok.SignedString(key)
			return signed
		}},
		{"nonsense", func() string { return "not.a.jwt" }},
		{"no bearer token at all", func() string { return "" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := auth.AuthenticateAgent(context.Background(), "Bearer "+tc.token()); err == nil {
				t.Fatal("expected the token to be refused")
			}
		})
	}
}

// TestAgentTokenMapsToTheSameLearnerEveryTime: the subject is the join between
// the authorization server and learners.auth_subject, and it is created on
// first sight.
func TestAgentTokenMapsToTheSameLearnerEveryTime(t *testing.T) {
	t.Parallel()

	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	jwks := jwksServer(t, key)
	auth, _ := newAgentAuth(t, key, jwks.URL)

	token := signToken(t, key, agentClaims(), testKID)
	first, err := auth.AuthenticateAgent(context.Background(), "Bearer "+token)
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.AuthenticateAgent(context.Background(), "Bearer "+token)
	if err != nil {
		t.Fatal(err)
	}
	if first.Learner.ID != second.Learner.ID {
		t.Fatalf("the same subject resolved to two Learners: %s and %s", first.Learner.ID, second.Learner.ID)
	}

	other := agentClaims()
	other["sub"] = "supabase-user-2"
	third, err := auth.AuthenticateAgent(context.Background(), "Bearer "+signToken(t, key, other, testKID))
	if err != nil {
		t.Fatal(err)
	}
	if third.Learner.ID == first.Learner.ID {
		t.Fatal("two different subjects must not share a Learner")
	}
}
