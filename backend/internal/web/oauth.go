package web

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/identity"
)

// The consent screen (api-contract.md, prerequisite 4). Supabase's OAuth
// server has no consent UI: it validates the Agent's authorization request and
// redirects the Learner to a page we host, with an `authorization_id`. These
// two calls are what that page reads and writes.
//
// Both are proxies. The provider decides everything — which client is asking,
// whether the Learner has consented before, and where the browser goes next —
// and the backend's whole job is to make the call with the Learner's own
// access token so that no Supabase code has to run in the browser (ADR-0004).

// GET /api/oauth/authorization?authorization_id=…
func (a *API) getAuthorization(c *gin.Context) {
	request, err := a.auth.AuthorizationDetails(c.Request.Context(), caller(c), c.Query("authorization_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, newAuthorizationRequestView(request))
}

type authorizationDecision struct {
	AuthorizationID string `json:"authorization_id"`
	Decision        string `json:"decision"`
}

// POST /api/oauth/authorization/decision
//
// Denial is a normal outcome and answers 200: the provider replies with a
// redirect back to the Agent carrying error=access_denied, and a Learner who
// says no has not made a mistake to be reported as one.
func (a *API) postAuthorizationDecision(c *gin.Context) {
	var body authorizationDecision
	if err := c.ShouldBindJSON(&body); err != nil {
		respondError(c, apierr.BadRequest(`Send {"authorization_id": "...", "decision": "approve" | "deny"}.`))
		return
	}
	decision, err := identity.ParseDecision(body.Decision)
	if err != nil {
		respondError(c, err)
		return
	}
	redirect, err := a.auth.DecideAuthorization(c.Request.Context(), caller(c), body.AuthorizationID, decision)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, AuthorizationDecisionView{RedirectURL: redirect})
}
