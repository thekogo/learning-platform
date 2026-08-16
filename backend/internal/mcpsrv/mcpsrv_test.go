package mcpsrv_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/identity/identitytest"
	"github.com/thekogo/learning-platform/backend/internal/mcpsrv"
)

func init() { gin.SetMode(gin.TestMode) }

const (
	testKID      = "test-key"
	testIssuer   = "https://project.supabase.co/auth/v1"
	testResource = "https://api.example.com/mcp"
)

type mcpHarness struct {
	router    *gin.Engine
	token     string
	directory *identitytest.Directory
}

func newMCPHarness(t *testing.T) mcpHarness {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": testKID, "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString([]byte{0x01, 0x00, 0x01}),
		}}})
	}))
	t.Cleanup(jwks.Close)

	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub": "supabase-user-1", "email": "learner@example.com",
		"aud": testResource, "iss": testIssuer,
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	tok.Header["kid"] = testKID
	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	dir := identitytest.NewDirectory()
	auth := identity.NewAuthenticator(
		identity.NewJWTVerifier(identity.NewKeySet(jwks.URL, nil), testIssuer),
		identitytest.NewProvider(), dir, identitytest.NewSessions(),
		identity.Options{MCPAudience: testResource})

	// The handshake and the tool list touch no data, so the service may be nil
	// here: this suite is about the transport, which ADR-0003 pins down
	// precisely and phase-0 measured against a real client.
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := mcpsrv.New(nil, auth, mcpsrv.Options{
		ResourceURL:         testResource,
		AuthorizationServer: testIssuer,
		MetadataURL:         "https://api.example.com/.well-known/oauth-protected-resource",
		DatabaseReady:       true,
	}, quiet)

	r := gin.New()
	srv.Mount(r)
	return mcpHarness{router: r, token: signed, directory: dir}
}

func (h mcpHarness) rpc(t *testing.T, body string, authorize bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// What Claude Code 2.1.226 sends, per phase-0-findings.
	req.Header.Set("Accept", "application/json, text/event-stream")
	if authorize {
		req.Header.Set("Authorization", "Bearer "+h.token)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

const initializeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` +
	`"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"Claude Code","version":"2.1.226"}}}`

// TestInitializeHandshake is the addition phase-0 forced onto ADR-0003: a pure
// sessionless server fails hard against the clients that exist, so the
// handshake has to work.
func TestInitializeHandshake(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	rec := h.rpc(t, initializeRequest, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q; the endpoint must answer plain JSON and never open SSE", ct)
	}
	if sid := rec.Header().Get("Mcp-Session-Id"); sid != "" {
		t.Errorf("a session id was minted (%q); ADR-0003 says the server is stateless", sid)
	}

	var reply struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
			Instructions string `json:"instructions"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the reply is not one JSON object: %v\n%s", err, rec.Body.String())
	}
	if len(reply.Error) > 0 {
		t.Fatalf("initialize failed: %s", reply.Error)
	}
	if reply.Result.ProtocolVersion != "2025-11-25" {
		t.Errorf("negotiated %q, want the revision the client asked for", reply.Result.ProtocolVersion)
	}
	if reply.Result.ServerInfo.Name == "" {
		t.Error("the handshake should name the server")
	}
	if !strings.Contains(reply.Result.Instructions, "Reference") {
		t.Error("the instructions are what the Agent reads first; they must state the Reference rule")
	}
}

// TestInitializeRecordsTheAgentsClientName: the onboarding page's indicator has
// no other source for the client's name.
func TestInitializeRecordsTheAgentsClientName(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	h.rpc(t, initializeRequest, true)

	if len(h.directory.AgentSeen) == 0 {
		t.Fatal("the Agent connection was not recorded")
	}
	if h.directory.AgentSeen[0] != "Claude Code" {
		t.Errorf("recorded client name %q, want \"Claude Code\"", h.directory.AgentSeen[0])
	}
}

// TestToolsListAdvertisesTheContract keeps the exposed surface honest against
// docs/api-contract.md, and keeps the descriptions from quietly emptying out.
func TestToolsListAdvertisesTheContract(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	rec := h.rpc(t, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var reply struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("decoding: %v\n%s", err, rec.Body.String())
	}

	byName := map[string]string{}
	for _, tool := range reply.Result.Tools {
		byName[tool.Name] = tool.Description
	}
	want := []string{
		"list_roadmaps", "create_roadmap", "update_roadmap",
		"add_milestone", "update_milestone", "delete_milestone",
		"reorder_milestones", "attach_quiz", "update_quiz",
		"get_progress", "get_attempt_detail", "publish_roadmap",
		"get_milestone", "get_milestones",
		"append_to_milestone", "patch_milestone_section", "merge_milestones", "get_quiz",
		"update_quiz_question", "search_content", "get_milestone_history", "restore_milestone_version",
	}
	for _, name := range want {
		desc, ok := byName[name]
		if !ok {
			t.Errorf("the contract lists %s and the server does not expose it", name)
			continue
		}
		if len(desc) < 80 {
			t.Errorf("%s has a %d character description; the descriptions are the product's real API", name, len(desc))
		}
	}
	if len(byName) != len(want) {
		t.Errorf("the server exposes %d tools, the contract lists %d: %v", len(byName), len(want), byName)
	}

	// The rule that matters most has to be stated where the Agent will read it.
	for _, name := range []string{"create_roadmap", "add_milestone", "update_milestone"} {
		if !strings.Contains(byName[name], "Reference") {
			t.Errorf("%s does not mention the Reference rule", name)
		}
	}
	for _, name := range []string{
		"create_roadmap", "add_milestone", "attach_quiz", "update_quiz", "reorder_milestones",
		"append_to_milestone", "patch_milestone_section", "merge_milestones",
		"update_quiz_question", "restore_milestone_version",
	} {
		if !strings.Contains(byName[name], "client_request_id") {
			t.Errorf("%s is a write tool and does not document client_request_id", name)
		}
	}
}

// TestNoSSEAndNoSessionTeardown: ADR-0003 answers the standalone GET stream and
// the DELETE teardown with 405, and phase-0 measured that clients shrug it off.
func TestNoSSEAndNoSessionTeardown(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/mcp", nil)
			req.Header.Set("Accept", "text/event-stream")
			req.Header.Set("Authorization", "Bearer "+h.token)
			rec := httptest.NewRecorder()
			h.router.ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status %d, want 405", rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != "POST" {
				t.Errorf("Allow = %q, want POST", allow)
			}
		})
	}
}

func TestUnauthenticatedCallsAreRefusedWithDiscovery(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	rec := h.rpc(t, initializeRequest, false)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401: %s", rec.Code, rec.Body.String())
	}
	challenge := rec.Header().Get("WWW-Authenticate")
	if !strings.Contains(challenge, "resource_metadata=") {
		t.Errorf("WWW-Authenticate = %q; an Agent needs the metadata URL to start the OAuth flow", challenge)
	}
}

// TestProtectedResourceMetadata is the RFC 9728 document an Agent reads to
// find the authorization server.
func TestProtectedResourceMetadata(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	for _, path := range []string{
		"/.well-known/oauth-protected-resource",
		"/.well-known/oauth-protected-resource/mcp",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			h.router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			var doc struct {
				Resource             string   `json:"resource"`
				AuthorizationServers []string `json:"authorization_servers"`
				BearerMethods        []string `json:"bearer_methods_supported"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			raw := map[string]any{}
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if doc.Resource != testResource {
				t.Errorf("resource = %q, want %q", doc.Resource, testResource)
			}
			if len(doc.AuthorizationServers) != 1 || doc.AuthorizationServers[0] != testIssuer {
				t.Errorf("authorization_servers = %v", doc.AuthorizationServers)
			}
			if len(doc.BearerMethods) == 0 {
				t.Error("bearer_methods_supported should say how to present the token")
			}
			// No scopes, on purpose. A client that reads a scope from here asks
			// the authorization server for it, and Supabase refuses anything
			// outside its own OIDC set with `unsupported scope` — killing the
			// flow before the consent screen. Advertising one we invented was
			// measured doing exactly that. Access is all-or-nothing anyway, so
			// there is no scope to name.
			if _, present := raw["scopes_supported"]; present {
				t.Errorf("scopes_supported must not be advertised: %v", raw["scopes_supported"])
			}
		})
	}
}

// TestServerInstructionsUseTheUbiquitousLanguage: the instructions are the
// Agent's only briefing, and CONTEXT.md is what the words have to mean.
func TestServerInstructionsUseTheUbiquitousLanguage(t *testing.T) {
	t.Parallel()

	h := newMCPHarness(t)
	rec := h.rpc(t, initializeRequest, true)
	var reply struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	for _, term := range []string{"Roadmap", "Milestone", "Reference", "Quiz", "Attempt", "Confidence", "Learner"} {
		if !strings.Contains(reply.Result.Instructions, term) {
			t.Errorf("the instructions never mention %q", term)
		}
	}
	for _, banned := range []string{"Course", "Lesson", "Module", "Submission"} {
		if strings.Contains(reply.Result.Instructions, banned) {
			t.Errorf("the instructions use %q, which CONTEXT.md rules out", banned)
		}
	}
}
