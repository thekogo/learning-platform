package service

import "time"

// The wire shapes, exactly as docs/api-contract.md fixes them under "Response
// bodies". The frontend is built against these, so the json tags are the
// contract and not a style choice: snake_case, nothing renamed to suit Go, and
// nullable fields serialised as null rather than omitted so the key is always
// present.
//
// They live here rather than in internal/web because the MCP tools answer with
// several of them too, and one definition is the only way the two surfaces
// cannot drift.

// LearnerView is `Learner` — GET /api/auth/session.
type LearnerView struct {
	ID        string    `json:"id"`
	Email     *string   `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// ConnectionStatusView is `ConnectionStatus` — GET /api/connection-status.
//
// `connected` means the Learner's Agent has reached this server at least once.
// It is deliberately not "connected right now": the MCP endpoint is stateless
// and holds no connection, so there is nothing live to report.
type ConnectionStatusView struct {
	Connected  bool       `json:"connected"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	ClientName *string    `json:"client_name"`
}

// MilestoneProgressView is `MilestoneProgress`. Confidence is the Learner's own
// rating and is null until they give one.
type MilestoneProgressView struct {
	Status      string     `json:"status"`
	Confidence  *int       `json:"confidence"`
	CompletedAt *time.Time `json:"completed_at"`
}

// MilestoneQuizSummary is `MilestoneQuizSummary`. The scores are counts of
// correct answers, never percentages, and mean nothing without question_count.
type MilestoneQuizSummary struct {
	AttemptCount  int        `json:"attempt_count"`
	LatestScore   *int       `json:"latest_score"`
	BestScore     *int       `json:"best_score"`
	QuestionCount *int       `json:"question_count"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
}

// RoadmapSummary is `RoadmapSummary` — one line of GET /api/roadmaps, and the
// Agent's orientation call. Owned is false for a Roadmap reached by sharing
// rather than authored by this Learner; ForkedFrom is set when this Roadmap
// began as a Fork of someone else's.
type RoadmapSummary struct {
	ID                string     `json:"id"`
	Title             string     `json:"title"`
	Goal              string     `json:"goal"`
	Owned             bool       `json:"owned"`
	ForkedFrom        *string    `json:"forked_from_roadmap_id"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	MilestoneCount    int        `json:"milestone_count"`
	CompletedCount    int        `json:"completed_count"`
	InProgressCount   int        `json:"in_progress_count"`
	AverageConfidence *float64   `json:"average_confidence"`
	AttemptCount      int        `json:"attempt_count"`
	LastActivityAt    *time.Time `json:"last_activity_at"`
}

// PublishedVersionView is `PublishedVersion` — POST /api/roadmaps/{id}/publish.
type PublishedVersionView struct {
	ID          string    `json:"id"`
	RoadmapID   string    `json:"roadmap_id"`
	Title       string    `json:"title"`
	Goal        string    `json:"goal"`
	PublishedAt time.Time `json:"published_at"`
}

// SharedRoadmapDetail is `SharedRoadmapDetail` — GET /api/roadmaps/{id}/shared,
// the content of a Roadmap's latest Published Version. Owned is true when the
// caller is previewing what they themselves published; Enrollment is present
// only once the caller has actually enrolled, pinned or not.
type SharedRoadmapDetail struct {
	ID          string              `json:"id"`
	Title       string              `json:"title"`
	Goal        string              `json:"goal"`
	PublishedAt time.Time           `json:"published_at"`
	Owned       bool                `json:"owned"`
	Enrollment  *EnrollmentView     `json:"enrollment"`
	Milestones  []MilestoneListItem `json:"milestones"`
}

// EnrollmentView is `Enrollment`.
type EnrollmentView struct {
	ID          string     `json:"id"`
	RoadmapID   string     `json:"roadmap_id"`
	StartedAt   time.Time  `json:"started_at"`
	LastResetAt *time.Time `json:"last_reset_at"`
}

// MilestoneListItem is `MilestoneListItem`. It carries no body: the contract's
// list shapes never do.
type MilestoneListItem struct {
	ID             string                `json:"id"`
	Ordinal        int                   `json:"ordinal"`
	Title          string                `json:"title"`
	HasQuiz        bool                  `json:"has_quiz"`
	ReferenceCount int                   `json:"reference_count"`
	Progress       MilestoneProgressView `json:"progress"`
	Quiz           *MilestoneQuizSummary `json:"quiz"`
}

// RoadmapDetail is GET /api/roadmaps/{id}.
type RoadmapDetail struct {
	ID         string              `json:"id"`
	Title      string              `json:"title"`
	Goal       string              `json:"goal"`
	Owned      bool                `json:"owned"`
	ForkedFrom *string             `json:"forked_from_roadmap_id"`
	CreatedAt  time.Time           `json:"created_at"`
	UpdatedAt  time.Time           `json:"updated_at"`
	Enrollment *EnrollmentView     `json:"enrollment"`
	Milestones []MilestoneListItem `json:"milestones"`
}

// ReferenceView is `Reference` — an outside source a Milestone cites.
type ReferenceView struct {
	ID      string `json:"id"`
	Ordinal int    `json:"ordinal"`
	URL     string `json:"url"`
	Title   string `json:"title"`
}

// MilestoneDetail is GET /api/roadmaps/{id}/milestones/{mid}.
type MilestoneDetail struct {
	ID           string                `json:"id"`
	RoadmapID    string                `json:"roadmap_id"`
	RoadmapTitle string                `json:"roadmap_title"`
	Ordinal      int                   `json:"ordinal"`
	Title        string                `json:"title"`
	Body         string                `json:"body"`
	References   []ReferenceView       `json:"references"`
	HasQuiz      bool                  `json:"has_quiz"`
	Progress     MilestoneProgressView `json:"progress"`
	// Suggested order only. The Learner may study in any order, so these are
	// navigation hints and never a gate.
	PreviousMilestoneID *string `json:"previous_milestone_id"`
	NextMilestoneID     *string `json:"next_milestone_id"`
	// Revision is 0 on a pinned/Published view — a Published Milestone has no
	// Revision at all (ADR-0005: a Revision only exists on the Draft).
	Revision int `json:"revision"`
	// IsOwner is what the frontend gates Editor Mode's toggle on — see
	// ADR-0006. False on a pinned/Published view, even one the caller
	// eventually forks by editing.
	IsOwner bool `json:"is_owner"`
}

// AttemptSummary is one line of GET .../attempts, which returns counts only.
type AttemptSummary struct {
	AttemptID     string    `json:"attempt_id"`
	CorrectCount  int       `json:"correct_count"`
	QuestionCount int       `json:"question_count"`
	SubmittedAt   time.Time `json:"submitted_at"`
}
