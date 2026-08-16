package web

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
)

const callerKey = "learning-platform/caller"

// requireSession resolves the `lp_session` cookie onto a Learner.
//
// The cookie is opaque. Everything behind it — the hash lookup, the
// identity-provider tokens, and their transparent refresh — happens inside
// internal/identity, which is the one place a credential becomes a Learner id.
func (a *API) requireSession(c *gin.Context) {
	token, err := c.Cookie(a.cookie.Name)
	if err != nil || token == "" {
		respondError(c, apierr.Unauthenticated("Not signed in."))
		c.Abort()
		return
	}
	caller, err := a.auth.AuthenticateSession(c.Request.Context(), token)
	if err != nil {
		if e := apierr.From(err); e.Status == http.StatusUnauthorized {
			a.clearSessionCookie(c)
		}
		respondError(c, err)
		c.Abort()
		return
	}
	c.Set(callerKey, caller)
	c.Next()
}

// caller returns the authenticated Learner for this request.
func caller(c *gin.Context) identity.Caller {
	v, _ := c.Get(callerKey)
	call, _ := v.(identity.Caller)
	return call
}

func (a *API) setSessionCookie(c *gin.Context, token string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:        a.cookie.Name,
		Value:       token,
		Path:        "/",
		Domain:      a.cookie.Domain,
		MaxAge:      int(a.cookie.MaxAge.Seconds()),
		HttpOnly:    true,
		Secure:      a.cookie.Secure,
		SameSite:    a.cookie.SameSite,
		Partitioned: a.cookie.Partitioned,
	})
}

func (a *API) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		// Every attribute that identifies the cookie has to match the one that set
		// it, `Partitioned` included: a clear written into the unpartitioned jar
		// leaves the partitioned session cookie sitting there, and signing out
		// would not sign anyone out.
		Name:        a.cookie.Name,
		Value:       "",
		Path:        "/",
		Domain:      a.cookie.Domain,
		MaxAge:      -1,
		HttpOnly:    true,
		Secure:      a.cookie.Secure,
		SameSite:    a.cookie.SameSite,
		Partitioned: a.cookie.Partitioned,
	})
}
