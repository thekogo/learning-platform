package web

import (
	"github.com/thekogo/learning-platform/backend/internal/identity"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

// The list envelopes. Everything else on the wire is defined in
// internal/service, because the MCP tools answer with the same shapes and one
// definition is the only way the two surfaces cannot drift.

// RoadmapListView is GET /api/roadmaps.
type RoadmapListView struct {
	Roadmaps []service.RoadmapSummary `json:"roadmaps"`
}

// AttemptListView is GET /api/roadmaps/{id}/milestones/{mid}/attempts —
// counts only. One Attempt's per-question detail is a separate read.
type AttemptListView struct {
	Attempts []service.AttemptSummary `json:"attempts"`
}

// SignupView is `SignupResult`. `signed_in` is false when the provider
// registered the account but issued no session, which happens when the project
// requires email confirmation; the Learner must then sign in.
type SignupView struct {
	Learner  service.LearnerView `json:"learner"`
	SignedIn bool                `json:"signed_in"`
}

// PasswordResetView is POST /api/auth/reset-password.
//
// It is the same shape as SignupView and deliberately a separate type, because
// `signed_in` means something different here: false does not mean the account
// is unconfirmed, it means the password was changed and the provider would not
// open a new session, so the Learner must sign in with the password they have
// just chosen.
type PasswordResetView struct {
	Learner  service.LearnerView `json:"learner"`
	SignedIn bool                `json:"signed_in"`
}

// AuthorizationRequestView is `AuthorizationRequest` — GET
// /api/oauth/authorization, the consent screen.
//
// It says what is asking and for what, and nothing about how the backend
// found out: no provider token, and no id of ours.
type AuthorizationRequestView struct {
	AuthorizationID string   `json:"authorization_id"`
	ClientName      string   `json:"client_name"`
	RedirectURI     string   `json:"redirect_uri"`
	Scopes          []string `json:"scopes"`
	AlreadyApproved bool     `json:"already_approved"`
	RedirectURL     *string  `json:"redirect_url"`
}

// AuthorizationDecisionView is POST /api/oauth/authorization/decision. The
// frontend sends the browser to redirect_url and does not read it — an
// approval and a denial are the same shape, one carrying error=access_denied.
type AuthorizationDecisionView struct {
	RedirectURL string `json:"redirect_url"`
}

func newAuthorizationRequestView(r identity.AuthorizationRequest) AuthorizationRequestView {
	view := AuthorizationRequestView{
		AuthorizationID: r.AuthorizationID,
		ClientName:      r.ClientName,
		RedirectURI:     r.RedirectURI,
		// `scopes` is a list on the wire whether or not there are any, so an
		// absent scope string must not serialise as null.
		Scopes:          r.Scopes,
		AlreadyApproved: r.AlreadyApproved,
	}
	if view.Scopes == nil {
		view.Scopes = []string{}
	}
	if r.RedirectURL != "" {
		view.RedirectURL = &r.RedirectURL
	}
	return view
}
