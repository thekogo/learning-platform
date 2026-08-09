package web

import "github.com/thekogo/learning-platform/backend/internal/service"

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
