// Package config loads the backend's settings from the environment.
//
// Nothing here reaches for a default that would only be correct on one
// machine: there is no live Supabase project and no live database yet, so the
// server must be fully describable by environment variables.
//
// Browser and Agent arrive by different doors and are configured separately:
// the browser presents an opaque cookie the backend minted, the Agent presents
// an OAuth access token Supabase minted.
//
//	PORT                       HTTP port (default 8080)
//	DATABASE_URL               Postgres connection string. Empty starts the
//	                           server without a database, which is useful for a
//	                           smoke test but fails every data endpoint.
//
//	SUPABASE_URL               Base URL of the Supabase project. The backend
//	                           calls its Auth REST API server-side; the browser
//	                           never sees it.
//	SUPABASE_ANON_KEY          The project's anon key, sent as the `apikey`
//	                           header on those calls. Server-side only.
//
//	SESSION_COOKIE_NAME        Cookie holding the opaque session token
//	                           (default "lp_session").
//	SESSION_COOKIE_DOMAIN      Cookie domain. Empty means host-only.
//	SESSION_COOKIE_INSECURE    Set to "true" to drop the Secure attribute. Only
//	                           for plain-HTTP local development.
//	SESSION_COOKIE_SAMESITE    "lax" (default) or "none". Lax requires the
//	                           frontend and the API to share one registrable
//	                           domain. "none" lifts that and makes the session a
//	                           third-party cookie; it forces Secure and
//	                           Partitioned (CHIPS) on, the latter because Chrome
//	                           blocks unpartitioned third-party cookies outright.
//	                           Safari before 18.4 blocks them either way, so
//	                           "none" is a way to get a split-origin deployment
//	                           working, not a place to leave it.
//	SESSION_TTL                How long a browser session lives (default 720h).
//	SESSION_REFRESH_LEEWAY     How close to provider_expires_at the middleware
//	                           refreshes the provider tokens (default 2m).
//
//	JWKS_URL                   Supabase JWKS endpoint, used to validate Agent
//	                           OAuth tokens on /mcp.
//	JWT_ISSUER                 Expected `iss` on those tokens. Empty disables.
//	MCP_JWT_AUDIENCE           Expected `aud` on Agent OAuth tokens. Per
//	                           phase-0-findings this is the MCP endpoint URL,
//	                           stamped by a Custom Access Token Hook. Defaults
//	                           to PUBLIC_BASE_URL + "/mcp".
//	OAUTH_AUTHORIZATION_SERVER Authorization server advertised in the RFC 9728
//	                           document. Defaults to SUPABASE_URL.
//
//	PUBLIC_BASE_URL            Externally visible base URL of this service.
//	DUPLICATE_GUARD_WINDOW     How recent a same-titled row must be for the
//	                           content-based duplicate guard to fire (default 10m).
//	CORS_ALLOWED_ORIGINS       Comma-separated origins the browser app is served
//	                           from. The frontend is on Vercel and the API is
//	                           not, so without this the browser refuses every
//	                           call. Credentials are always allowed, because the
//	                           session is a cookie.
//	GIN_MODE                   Gin's own mode; "release" in production.
package config

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the fully resolved runtime configuration.
type Config struct {
	Port        int
	DatabaseURL string

	SupabaseURL     string
	SupabaseAnonKey string

	SessionCookieName     string
	SessionCookieDomain   string
	SessionCookieSecure   bool
	SessionCookieSameSite http.SameSite
	SessionTTL            time.Duration
	SessionRefreshLeeway  time.Duration

	JWKSURL                  string
	JWTIssuer                string
	MCPAudience              string
	OAuthAuthorizationServer string

	PublicBaseURL        string
	DuplicateGuardWindow time.Duration
	CORSAllowedOrigins   []string
}

// MCPResourceURL is the canonical identifier of this resource server, used
// both as the `resource` field of the protected-resource document and as the
// audience an Agent's token must carry.
func (c Config) MCPResourceURL() string {
	return strings.TrimRight(c.PublicBaseURL, "/") + "/mcp"
}

// Load reads the configuration from the process environment.
func Load() (Config, error) {
	c := Config{
		Port:                     8080,
		DatabaseURL:              os.Getenv("DATABASE_URL"),
		SupabaseURL:              strings.TrimRight(os.Getenv("SUPABASE_URL"), "/"),
		SupabaseAnonKey:          os.Getenv("SUPABASE_ANON_KEY"),
		SessionCookieName:        envOr("SESSION_COOKIE_NAME", "lp_session"),
		SessionCookieDomain:      os.Getenv("SESSION_COOKIE_DOMAIN"),
		SessionCookieSecure:      os.Getenv("SESSION_COOKIE_INSECURE") != "true",
		SessionCookieSameSite:    sameSite(os.Getenv("SESSION_COOKIE_SAMESITE")),
		SessionTTL:               30 * 24 * time.Hour,
		SessionRefreshLeeway:     2 * time.Minute,
		JWKSURL:                  os.Getenv("JWKS_URL"),
		JWTIssuer:                os.Getenv("JWT_ISSUER"),
		MCPAudience:              os.Getenv("MCP_JWT_AUDIENCE"),
		OAuthAuthorizationServer: os.Getenv("OAUTH_AUTHORIZATION_SERVER"),
		PublicBaseURL:            envOr("PUBLIC_BASE_URL", "http://localhost:8080"),
		DuplicateGuardWindow:     10 * time.Minute,
	}

	if v := os.Getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("PORT: %w", err)
		}
		c.Port = p
	}
	for _, d := range []struct {
		key string
		dst *time.Duration
	}{
		{"DUPLICATE_GUARD_WINDOW", &c.DuplicateGuardWindow},
		{"SESSION_TTL", &c.SessionTTL},
		{"SESSION_REFRESH_LEEWAY", &c.SessionRefreshLeeway},
	} {
		if v := os.Getenv(d.key); v != "" {
			parsed, err := time.ParseDuration(v)
			if err != nil {
				return Config{}, fmt.Errorf("%s: %w", d.key, err)
			}
			*d.dst = parsed
		}
	}
	if v := os.Getenv("CORS_ALLOWED_ORIGINS"); v != "" {
		for _, origin := range strings.Split(v, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				c.CORSAllowedOrigins = append(c.CORSAllowedOrigins, origin)
			}
		}
	}
	if c.MCPAudience == "" {
		c.MCPAudience = c.MCPResourceURL()
	}
	if c.OAuthAuthorizationServer == "" {
		c.OAuthAuthorizationServer = c.SupabaseURL
	}
	if c.JWKSURL == "" && c.SupabaseURL != "" {
		c.JWKSURL = c.SupabaseURL + "/auth/v1/.well-known/jwks.json"
	}
	return c, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// sameSite reads SESSION_COOKIE_SAMESITE.
//
// Anything unrecognised — including empty — is Lax, the value the contract
// assumes. Only an explicit "none" opts into a third-party cookie, because
// doing that by typo is not a mistake worth making silently.
func sameSite(v string) http.SameSite {
	if strings.EqualFold(strings.TrimSpace(v), "none") {
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}
