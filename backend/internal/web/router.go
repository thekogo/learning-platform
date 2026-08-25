// Package web is the browser-facing HTTP API.
//
// It is a backend-for-frontend: the browser talks to it and to nothing else,
// not Postgres and not Supabase (ADR-0004, amended). Handlers here parse,
// authorise by session, and format — every rule they enforce lives in
// internal/service.
package web

import (
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// CookieOptions describes how the session cookie is written.
type CookieOptions struct {
	Name   string
	Domain string
	Secure bool
	MaxAge time.Duration
	// SameSite is Lax by default, which requires the frontend and the API to
	// share one registrable domain — the arrangement api-contract.md
	// prerequisite 1 describes.
	//
	// `None` lifts that requirement and is the only way a split-origin
	// deployment can send the cookie at all, at the cost of making it a
	// third-party cookie: Safari blocks those outright and Chrome is phasing
	// them out, so a deployment that relies on it can stop working without any
	// change of ours. It also demands Secure, which is enforced below.
	SameSite http.SameSite
	// Partitioned adds the CHIPS attribute, which is what keeps a `SameSite=None`
	// session working in a browser that blocks third-party cookies. The cookie is
	// stored in a jar keyed by the top-level site rather than the shared one, so
	// blocking no longer applies to it.
	//
	// Nothing is lost by partitioning here. The jar is keyed by the site the
	// Learner is *looking at*, and the only such site is the web app; an Agent
	// never presents this cookie, it presents an OAuth token. Set automatically
	// alongside `SameSite=None` below, because that mode exists in this codebase
	// for exactly one reason — the split-origin deployment — and in that
	// deployment the cookie is always third-party.
	Partitioned bool
}

// An API is the browser-facing handler set.
type API struct {
	svc    *service.Service
	auth   *identity.Authenticator
	cookie CookieOptions
}

// NewAPI builds the browser-facing API.
func NewAPI(svc *service.Service, auth *identity.Authenticator, cookie CookieOptions) *API {
	if cookie.Name == "" {
		cookie.Name = "lp_session"
	}
	if cookie.MaxAge <= 0 {
		cookie.MaxAge = 30 * 24 * time.Hour
	}
	// The zero value of http.SameSite is 0, not SameSiteDefaultMode — that
	// constant is iota+1. An unset field must still mean Lax.
	if cookie.SameSite == 0 || cookie.SameSite == http.SameSiteDefaultMode {
		cookie.SameSite = http.SameSiteLaxMode
	}
	// A `SameSite=None` cookie without `Secure` is rejected by every browser, so
	// the combination would produce exactly the symptom this setting exists to
	// avoid: no cookie, and nothing said about why. `Partitioned` rides along for
	// the same reason: without it Chrome's third-party cookie blocking drops the
	// `Set-Cookie` on the floor and the Learner is bounced back to the sign-in
	// form having apparently signed in successfully.
	if cookie.SameSite == http.SameSiteNoneMode {
		cookie.Secure = true
		cookie.Partitioned = true
	}
	return &API{svc: svc, auth: auth, cookie: cookie}
}

// Mount registers every route under /api on r.
func (a *API) Mount(r gin.IRouter) {
	api := r.Group("/api")

	auth := api.Group("/auth")
	auth.POST("/signup", a.signup)
	auth.POST("/login", a.login)
	auth.POST("/logout", a.logout)
	// No session middleware: whoever is resetting a password has, by
	// definition, lost the one they had. The recovery token is the credential.
	auth.POST("/reset-password", a.resetPassword)
	auth.GET("/session", a.requireSession, a.session)

	// There is no GET /api/me: it overlapped /api/auth/session, which returns
	// the Learner, and /api/connection-status, which covers the Agent.
	in := api.Group("")
	in.Use(a.requireSession)
	// The consent screen is a website page like any other, so it sits behind
	// the same session middleware: an Agent bearer token must never be able to
	// approve an Agent.
	in.GET("/oauth/authorization", a.getAuthorization)
	in.POST("/oauth/authorization/decision", a.postAuthorizationDecision)
	in.GET("/connection-status", a.connectionStatus)
	in.GET("/roadmaps", a.listRoadmaps)
	in.GET("/roadmaps/:id", a.getRoadmap)
	in.DELETE("/roadmaps/:id", a.deleteRoadmap)
	in.POST("/roadmaps/:id/publish", a.publishRoadmap)
	in.GET("/roadmaps/:id/shared", a.getSharedRoadmap)
	in.POST("/roadmaps/:id/enroll", a.enrollInShared)
	in.GET("/roadmaps/:id/milestones/:mid", a.getMilestone)
	in.PUT("/roadmaps/:id/milestones/:mid", a.putMilestone)
	in.PUT("/roadmaps/:id/milestones/:mid/progress", a.putProgress)
	in.GET("/roadmaps/:id/milestones/:mid/quiz", a.getQuiz)
	in.POST("/roadmaps/:id/milestones/:mid/quiz/attempts", a.postAttempt)
	in.GET("/roadmaps/:id/milestones/:mid/attempts", a.listAttempts)
	in.GET("/roadmaps/:id/milestones/:mid/attempts/:aid", a.getAttempt)
	in.POST("/roadmaps/:id/enrollment/reset", a.resetEnrollment)
}

// CORS allows the browser app, served from another origin, to send its cookie.
// Credentials are always allowed and the origin is always echoed from an
// explicit allow-list: a wildcard origin and credentials cannot coexist.
func CORS(allowed []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && slices.Contains(allowed, origin) {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Max-Age", "600")
			h.Add("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// RequireDatabase short-circuits every data route when the server was started
// without a DATABASE_URL, rather than failing later with a driver error.
func RequireDatabase(ready bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !ready {
			respondError(c, apierr.Unavailable("This server has no database configured; set DATABASE_URL."))
			c.Abort()
			return
		}
		c.Next()
	}
}
