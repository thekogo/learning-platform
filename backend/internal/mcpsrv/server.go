// Package mcpsrv is the Agent-facing MCP endpoint.
//
// Per ADR-0003 it is stateless and never opens an SSE stream: one POST in, one
// JSON object out, no session id, and 405 on GET and DELETE. The `initialize`
// handshake is nonetheless implemented, because a pure sessionless server
// fails hard against the clients that exist today — Claude Code 2.1.226 speaks
// 2025-11-25 and does not fall back (phase-0-findings, spike 2).
package mcpsrv

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// Options configures the MCP endpoint.
type Options struct {
	// ResourceURL identifies this resource server: the `resource` field of the
	// RFC 9728 document, and the audience an Agent's token must carry.
	ResourceURL string
	// AuthorizationServer is the issuer an Agent should get a token from.
	AuthorizationServer string
	// MetadataURL is where the protected-resource document is served.
	MetadataURL string
	// Version is reported to the Agent in the initialize handshake.
	Version string
	// DatabaseReady is false when the server started with no DATABASE_URL.
	DatabaseReady bool
}

// A Server serves the MCP endpoint.
type Server struct {
	svc   *service.Service
	auth  *identity.Authenticator
	opts  Options
	cache *mcp.SchemaCache
	log   *slog.Logger
}

// New builds the MCP endpoint.
func New(svc *service.Service, auth *identity.Authenticator, opts Options, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	if opts.Version == "" {
		opts.Version = "1.0.0"
	}
	return &Server{svc: svc, auth: auth, opts: opts, cache: mcp.NewSchemaCache(), log: log}
}

// Mount registers POST /mcp and the protected-resource document.
func (s *Server) Mount(r gin.IRouter) {
	handler := mcp.NewStreamableHTTPHandler(s.serverFor, &mcp.StreamableHTTPOptions{
		// ADR-0003: no session, no SSE, one JSON object per response. The SDK's
		// stateless mode answers GET and DELETE with 405 and mints no session
		// id, which is exactly the shape the ADR asks for.
		Stateless:    true,
		JSONResponse: true,
		Logger:       s.log,
	})

	r.Any("/mcp", gin.WrapH(s.authenticate(handler)))
	r.GET("/.well-known/oauth-protected-resource", s.protectedResource)
	// RFC 9728 §3.1 also allows the resource's path to be appended, which is
	// what a client discovering https://host/mcp will try first.
	r.GET("/.well-known/oauth-protected-resource/mcp", s.protectedResource)
}

// callerKey carries the resolved Learner from the HTTP middleware to the
// per-request MCP server.
type callerKey struct{}

// authenticate resolves the Agent's OAuth token before the SDK sees the
// request, and answers non-POST methods itself so that a GET for the SSE
// stream gets 405 rather than 401.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			// ADR-0003: the standalone GET stream and the DELETE teardown are
			// both refused. Measured: clients shrug this off.
			w.Header().Set("Allow", "POST")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.opts.DatabaseReady {
			writeMCPError(w, apierr.Unavailable("This server has no database configured; set DATABASE_URL."), "")
			return
		}

		caller, err := s.auth.AuthenticateAgent(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			writeMCPError(w, apierr.From(err), s.wwwAuthenticate())
			return
		}
		next.ServeHTTP(w, r.WithContext(withCaller(r.Context(), caller)))
	})
}

func (s *Server) wwwAuthenticate() string {
	if s.opts.MetadataURL == "" {
		return `Bearer`
	}
	return fmt.Sprintf("Bearer resource_metadata=%q", s.opts.MetadataURL)
}

// serverFor builds an MCP server bound to the Learner who owns this request.
//
// A fresh Server per request is what keeps the endpoint stateless: nothing is
// shared between two Agents but the schema cache, which holds no Learner data.
func (s *Server) serverFor(r *http.Request) *mcp.Server {
	caller, ok := callerFrom(r.Context())
	if !ok {
		return nil
	}
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "learning-platform",
		Title:   "Learning platform",
		Version: s.opts.Version,
	}, &mcp.ServerOptions{
		Instructions: serverInstructions,
		SchemaCache:  s.cache,
		Logger:       s.log,
	})
	srv.AddReceivingMiddleware(s.recordAgentSeen(caller.Learner.ID))
	s.addTools(srv, caller.Learner.ID)
	return srv
}

// protectedResource serves the RFC 9728 document an Agent reads to discover
// where to get a token.
func (s *Server) protectedResource(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	// Deliberately no `scopes_supported`. RFC 9728 makes it optional, and this
	// document advertised `learning-platform` until a real client was pointed at
	// it: a client that reads that list and asks the authorization server for
	// the scope is refused with `invalid_request: unsupported scope`, before the
	// consent screen is ever reached. Measured against the live project.
	//
	// Supabase's OAuth server accepts only its own OIDC scopes, and access here
	// is all-or-nothing anyway (Q12) — so there is no scope to name. Saying
	// nothing is both true and the only thing that works.
	doc := gin.H{
		"resource":                 s.opts.ResourceURL,
		"bearer_methods_supported": []string{"header"},
	}
	// Advertising an empty authorization server would send an Agent nowhere;
	// leaving the field out at least says so honestly.
	if s.opts.AuthorizationServer != "" {
		doc["authorization_servers"] = []string{s.opts.AuthorizationServer}
	}
	c.JSON(http.StatusOK, doc)
}

// writeMCPError answers a JSON-RPC-shaped error, since the Agent is speaking
// JSON-RPC even when the failure is at the HTTP layer.
func writeMCPError(w http.ResponseWriter, e *apierr.Error, wwwAuthenticate string) {
	if wwwAuthenticate != "" && (e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden) {
		w.Header().Set("WWW-Authenticate", wwwAuthenticate)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(e.Status)
	fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, e.Code, e.Message)
}

// toolError turns a service error into something an Agent can act on.
//
// Validation failures and missing rows come back as tool errors with their
// message intact — the message is the whole point, it tells the Agent what to
// change. Anything unexpected is flattened so internals do not leak — but is
// logged first, with the tool name and the real error, or the flattening
// makes the failure undiagnosable from the server side too.
func (s *Server) toolError(ctx context.Context, tool string, err error) error {
	if err == nil {
		return nil
	}
	var e *apierr.Error
	if errors.As(err, &e) {
		if e.Status >= http.StatusInternalServerError {
			s.log.ErrorContext(ctx, "tool call failed with an internal error", "tool", tool, "error", err)
			return errors.New(e.Message)
		}
		return fmt.Errorf("%s: %s", e.Code, e.Message)
	}
	s.log.ErrorContext(ctx, "tool call failed with an unwrapped error", "tool", tool, "error", err)
	return errors.New("the platform could not complete that call")
}

// trimClientName keeps the onboarding page's display text sane.
func trimClientName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 120 {
		return name[:120]
	}
	return name
}
