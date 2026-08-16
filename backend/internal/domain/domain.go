// Package domain holds the platform's vocabulary and the two pieces of logic
// that must never differ between the web API and the MCP endpoint: what an
// Agent is allowed to submit, and how a Quiz is marked.
//
// Terms are exactly those of CONTEXT.md — Learner, Agent, Roadmap, Milestone,
// Reference, Quiz, Attempt, Enrollment, Confidence. Nothing here touches a
// database or an HTTP request, so all of it is directly testable.
package domain

import "time"

// Question types, matching the quiz_questions.question_type CHECK constraint.
const (
	QuestionMultipleChoice = "multiple_choice"
	QuestionShortAnswer    = "short_answer"
)

// Milestone progress statuses, matching the milestone_progress.status CHECK.
const (
	StatusNotStarted = "not_started"
	StatusInProgress = "in_progress"
	StatusDone       = "done"
)

// ---------------------------------------------------------------- authoring

// ReferenceInput is one outside source an Agent cites for a Milestone.
type ReferenceInput struct {
	URL   string `json:"url" jsonschema:"URL of the outside source, http(s) only."`
	Title string `json:"title,omitempty" jsonschema:"Human-readable name of the source."`
}

// ChoiceInput is one option of a multiple-choice Quiz question.
type ChoiceInput struct {
	Body      string `json:"body" jsonschema:"The text of this option."`
	IsCorrect bool   `json:"is_correct,omitempty" jsonschema:"True for the single correct option."`
}

// QuestionInput is one Quiz question as an Agent submits it, answer key included.
type QuestionInput struct {
	QuestionType    string        `json:"question_type" jsonschema:"Either multiple_choice or short_answer."`
	Prompt          string        `json:"prompt" jsonschema:"The question put to the Learner."`
	Choices         []ChoiceInput `json:"choices,omitempty" jsonschema:"multiple_choice only: at least 3 options, exactly one with is_correct true."`
	AcceptedAnswers []string      `json:"accepted_answers,omitempty" jsonschema:"short_answer only: at least one answer counted as correct, matched trimmed and case-insensitively."`
	Explanation     string        `json:"explanation,omitempty" jsonschema:"Shown to the Learner after marking. Never returned before."`
}

// QuizInput is a whole Quiz for one Milestone.
type QuizInput struct {
	Questions []QuestionInput `json:"questions" jsonschema:"At least 3 questions."`
}

// MilestoneInput is one sitting's worth of study as an Agent submits it.
type MilestoneInput struct {
	Title      string           `json:"title" jsonschema:"Short name of the Milestone."`
	Body       string           `json:"body,omitempty" jsonschema:"The study material itself, Markdown, at most 20 KB."`
	References []ReferenceInput `json:"references" jsonschema:"At least one outside source. Required, always."`
	Quiz       *QuizInput       `json:"quiz,omitempty" jsonschema:"Optional Quiz for this Milestone."`
}

// RoadmapInput is a whole Roadmap as an Agent submits it in one atomic call.
type RoadmapInput struct {
	Title      string           `json:"title" jsonschema:"Short name of the Roadmap."`
	Goal       string           `json:"goal,omitempty" jsonschema:"What the Learner will be able to do once finished."`
	Milestones []MilestoneInput `json:"milestones" jsonschema:"Between 3 and 30 Milestones, in the suggested study order."`
}

// ---------------------------------------------------------------- stored shapes

// Choice is a stored multiple-choice option, answer key included.
type Choice struct {
	ID        string
	Ordinal   int
	Body      string
	IsCorrect bool
}

// Question is a stored Quiz question, answer key included. Never serialise
// this to a Learner: see web.QuizView.
type Question struct {
	ID              string
	Ordinal         int
	QuestionType    string
	Prompt          string
	AcceptedAnswers []string
	Explanation     string
	Choices         []Choice
}

// Quiz is a stored Quiz with its questions and answer keys.
type Quiz struct {
	ID          string
	MilestoneID string
	Questions   []Question
	// Revision counts edits to this Quiz's questions, independently of its
	// Milestone's own Revision — see ADR-0005. Only meaningful on a live
	// Quiz; a Published one carries no revision concept at all.
	Revision int
}

// Reference is a stored outside source.
type Reference struct {
	ID      string
	Ordinal int
	URL     string
	Title   string
}

// Milestone is a stored Milestone. Body is empty in list responses, where the
// contract says Milestones are returned without their bodies.
type Milestone struct {
	ID             string
	RoadmapID      string
	Ordinal        int
	Title          string
	Body           string
	HasQuiz        bool
	ReferenceCount int
	References     []Reference
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// Revision counts edits to this Milestone's title/body/References,
	// independently of its Quiz's own Revision — see ADR-0005. Only
	// meaningful on a live Milestone; a Published one carries no revision
	// concept at all.
	Revision int
}

// MilestoneHistoryEntry is one snapshot of a Milestone's editable content,
// taken just before an overwriting write — the ring buffer ADR-0005's
// restore_milestone_version reads from. Newest first when listed.
type MilestoneHistoryEntry struct {
	ID          string
	MilestoneID string
	Title       string
	Body        string
	References  []Reference
	CapturedAt  time.Time
}

// Roadmap is a stored Roadmap.
type Roadmap struct {
	ID         string
	OwnerID    string
	Title      string
	Goal       string
	ForkedFrom *string
	DeletedAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Milestones []Milestone
}

// ---------------------------------------------------------------- sharing

// A PublishedVersion is a frozen snapshot of a Roadmap, released by its owner
// for others to learn from. It never changes once created.
type PublishedVersion struct {
	ID          string
	RoadmapID   string
	Title       string
	Goal        string
	PublishedAt time.Time
}

// A PublishedMilestone is one Milestone as it read at publish time.
type PublishedMilestone struct {
	ID             string
	Ordinal        int
	Title          string
	Body           string
	HasQuiz        bool
	ReferenceCount int
	References     []Reference
}

// Learner is a person learning something.
type Learner struct {
	ID              string
	AuthSubject     string
	Email           string
	AgentLastSeenAt *time.Time
	AgentClientName string
	CreatedAt       time.Time
}

// MilestoneProgress is one Learner's state on one Milestone, within their
// Enrollment. Confidence is self-reported and nil until rated.
type MilestoneProgress struct {
	MilestoneID   string
	Status        string
	Confidence    *int
	CompletedAt   *time.Time
	LatestScore   *int
	BestScore     *int
	QuestionCount *int
	AttemptCount  int
	LastAttemptAt *time.Time
}
