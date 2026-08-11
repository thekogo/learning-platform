package web

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// POST /api/auth/signup
func (a *API) signup(c *gin.Context) {
	var body credentials
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest("Send a JSON body with `email` and `password`."))
		return
	}
	result, err := a.auth.SignUp(c.Request.Context(), body.Email, body.Password, c.Request.UserAgent())
	if err != nil {
		respondError(c, err)
		return
	}
	// The cookie is set only when the provider actually issued a session.
	if result.SessionStarted {
		a.setSessionCookie(c, result.CookieToken)
	}
	c.JSON(http.StatusCreated, SignupView{
		Learner:  service.NewLearnerView(result.Caller.Learner),
		SignedIn: result.SessionStarted,
	})
}

// POST /api/auth/login
func (a *API) login(c *gin.Context) {
	var body credentials
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest("Send a JSON body with `email` and `password`."))
		return
	}
	result, err := a.auth.LogIn(c.Request.Context(), body.Email, body.Password, c.Request.UserAgent())
	if err != nil {
		respondError(c, err)
		return
	}
	a.setSessionCookie(c, result.CookieToken)
	c.JSON(http.StatusOK, service.NewLearnerView(result.Caller.Learner))
}

// POST /api/auth/logout
//
// Signing out twice is not a failure, so this answers 204 whether or not the
// cookie named a live session.
func (a *API) logout(c *gin.Context) {
	token, _ := c.Cookie(a.cookie.Name)
	if err := a.auth.LogOut(c.Request.Context(), token); err != nil {
		respondError(c, err)
		return
	}
	a.clearSessionCookie(c)
	c.Status(http.StatusNoContent)
}

// passwordReset is the body of POST /api/auth/reset-password. `access_token` is
// the recovery token the frontend lifted out of the URL fragment the
// provider's reset link redirected to, and stripped from the address bar.
type passwordReset struct {
	AccessToken string `json:"access_token"`
	Password    string `json:"password"`
}

// POST /api/auth/reset-password
//
// Answers 200 with a fresh session on success. `signed_in` is false when the
// password was changed but no new session could be opened; the response is
// still a success, because the password *was* changed and saying otherwise
// would send the Learner back to a reset link that no longer works.
func (a *API) resetPassword(c *gin.Context) {
	var body passwordReset
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest("Send a JSON body with `access_token` and `password`."))
		return
	}

	ctx := c.Request.Context()
	result, err := a.auth.ResetPassword(ctx, body.AccessToken, body.Password, c.Request.UserAgent())
	if err != nil {
		e := apierr.From(err)
		slog.WarnContext(ctx, "password reset refused",
			"outcome", "refused", "code", e.Code, "user_agent", c.Request.UserAgent())
		respondError(c, err)
		return
	}

	slog.InfoContext(ctx, "password reset",
		"outcome", "reset",
		"learner_id", result.Learner.ID,
		"user_agent", c.Request.UserAgent(),
		"sessions_revoked", result.RevokedSessions,
		"signed_in", result.SessionStarted,
		"provider_signout_failed", result.ProviderSignOutFailed)

	if result.SessionStarted {
		a.setSessionCookie(c, result.CookieToken)
	} else {
		// Every session this Learner had was just revoked, this browser's
		// included: leaving the old cookie in place only makes the next call 401.
		a.clearSessionCookie(c)
	}
	c.JSON(http.StatusOK, PasswordResetView{
		Learner:  service.NewLearnerView(result.Learner),
		SignedIn: result.SessionStarted,
	})
}

// GET /api/auth/session
func (a *API) session(c *gin.Context) {
	c.JSON(http.StatusOK, service.NewLearnerView(caller(c).Learner))
}
