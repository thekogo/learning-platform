package web

import (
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

// GET /api/auth/session
func (a *API) session(c *gin.Context) {
	c.JSON(http.StatusOK, service.NewLearnerView(caller(c).Learner))
}
