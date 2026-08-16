package service

import (
	"context"
	"fmt"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// Tool names for the Agent-facing read surface added by ADR-0005 to fix the
// problem that started it: an Agent can write a Milestone's body but had no
// way to read it back.
const (
	ToolGetMilestone  = "get_milestone"
	ToolGetMilestones = "get_milestones"
	ToolGetQuiz       = "get_quiz"
)

// AgentQuizChoiceView is one multiple_choice option as the authoring Agent
// reads it — unlike QuizChoice (the Learner-facing shape), is_correct is
// included: the caller here is always the Agent, never the Learner's
// browser.
type AgentQuizChoiceView struct {
	ID        string `json:"id"`
	Ordinal   int    `json:"ordinal"`
	Body      string `json:"body"`
	IsCorrect bool   `json:"is_correct"`
}

// AgentQuizQuestionView is one Quiz question as the authoring Agent reads
// it, answer key included.
type AgentQuizQuestionView struct {
	ID              string                `json:"id"`
	Ordinal         int                   `json:"ordinal"`
	QuestionType    string                `json:"question_type"`
	Prompt          string                `json:"prompt"`
	Choices         []AgentQuizChoiceView `json:"choices,omitempty"`
	AcceptedAnswers []string              `json:"accepted_answers,omitempty"`
	Explanation     string                `json:"explanation,omitempty"`
}

// AgentQuizView is a whole Quiz as the authoring Agent reads it, answer key
// included — unlike the web-facing QuizView, which strips it before it ever
// reaches the Learner's browser. Revision is nil for a Published (pinned)
// Quiz: it is an immutable snapshot with nothing to optimistically lock
// against, so nil is the accurate answer rather than a fabricated 0.
type AgentQuizView struct {
	QuizID    string                  `json:"quiz_id"`
	Revision  *int                    `json:"revision"`
	Questions []AgentQuizQuestionView `json:"questions"`
}

func newAgentQuizView(quiz domain.Quiz, revision *int) AgentQuizView {
	out := AgentQuizView{
		QuizID: quiz.ID, Revision: revision,
		Questions: make([]AgentQuizQuestionView, 0, len(quiz.Questions)),
	}
	for _, q := range quiz.Questions {
		question := AgentQuizQuestionView{
			ID: q.ID, Ordinal: q.Ordinal, QuestionType: q.QuestionType, Prompt: q.Prompt,
			AcceptedAnswers: q.AcceptedAnswers, Explanation: q.Explanation,
		}
		for _, c := range q.Choices {
			question.Choices = append(question.Choices,
				AgentQuizChoiceView{ID: c.ID, Ordinal: c.Ordinal, Body: c.Body, IsCorrect: c.IsCorrect})
		}
		out.Questions = append(out.Questions, question)
	}
	return out
}

// AgentMilestoneDetail is what get_milestone and get_milestones answer with
// — the authoring Agent's read of one Milestone: full body, References,
// Quiz with its answer key, revision, and the calling Learner's own
// progress. Works identically for owned and pinned (shared) content.
// Revision is nil for pinned/Published content, which has no revision
// concept. Progress is nil when the Learner has no Enrollment at all yet —
// not a fabricated not_started.
type AgentMilestoneDetail struct {
	RoadmapID   string                 `json:"roadmap_id"`
	MilestoneID string                 `json:"milestone_id"`
	Title       string                 `json:"title"`
	Ordinal     int                    `json:"ordinal"`
	Body        string                 `json:"body"`
	References  []ReferenceView        `json:"references"`
	Quiz        *AgentQuizView         `json:"quiz,omitempty"`
	Revision    *int                   `json:"revision"`
	Progress    *MilestoneProgressView `json:"progress"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

func referenceViews(refs []domain.Reference) []ReferenceView {
	out := make([]ReferenceView, 0, len(refs))
	for _, r := range refs {
		out = append(out, ReferenceView{ID: r.ID, Ordinal: r.Ordinal, URL: r.URL, Title: r.Title})
	}
	return out
}

// GetMilestoneForAgent reads one Milestone with its material, References,
// Quiz (answer key included), revision, and the calling Learner's own
// progress — owned, or pinned via sharing, exactly like every other read in
// this package. Named distinctly from the REST-facing GetMilestone in
// reading.go: the two answer different shapes to different audiences (the
// Learner's browser, which never sees an answer key, vs. the authoring
// Agent, which needs one), and Go does not allow two methods of the same
// name regardless of caller.
func (s *Service) GetMilestoneForAgent(ctx context.Context, learnerID, roadmapID, milestoneID string) (AgentMilestoneDetail, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return AgentMilestoneDetail{}, notFound(err, roadmapMissing(roadmapID))
	}

	if access.owned {
		m, err := s.store.GetMilestone(ctx, roadmapID, milestoneID)
		if err != nil {
			return AgentMilestoneDetail{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
		}
		revision := m.Revision
		out := AgentMilestoneDetail{
			RoadmapID: roadmapID, MilestoneID: m.ID, Title: m.Title, Ordinal: m.Ordinal, Body: m.Body,
			References: referenceViews(m.References), Revision: &revision, UpdatedAt: m.UpdatedAt,
		}
		if m.HasQuiz {
			quiz, err := s.store.QuizForMilestone(ctx, milestoneID)
			if err != nil {
				return AgentMilestoneDetail{}, err
			}
			quizRevision := quiz.Revision
			qv := newAgentQuizView(quiz, &quizRevision)
			out.Quiz = &qv
		}
		progress, err := s.agentProgressForOwned(ctx, learnerID, roadmapID, milestoneID)
		if err != nil {
			return AgentMilestoneDetail{}, err
		}
		out.Progress = progress
		return out, nil
	}

	m, err := s.store.GetPublishedMilestone(ctx, access.publishedVersionID, milestoneID)
	if err != nil {
		return AgentMilestoneDetail{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	pv, err := s.store.GetPublishedVersion(ctx, access.publishedVersionID)
	if err != nil {
		return AgentMilestoneDetail{}, err
	}
	out := AgentMilestoneDetail{
		RoadmapID: roadmapID, MilestoneID: m.ID, Title: m.Title, Ordinal: m.Ordinal, Body: m.Body,
		References: referenceViews(m.References), UpdatedAt: pv.PublishedAt,
	}
	if m.HasQuiz {
		quiz, err := s.store.PublishedQuizForMilestone(ctx, milestoneID)
		if err != nil {
			return AgentMilestoneDetail{}, err
		}
		qv := newAgentQuizView(quiz, nil)
		out.Quiz = &qv
	}
	progress, err := s.agentProgressForPinned(ctx, access, milestoneID)
	if err != nil {
		return AgentMilestoneDetail{}, err
	}
	out.Progress = progress
	return out, nil
}

// agentProgressForOwned resolves the calling Learner's own progress on one of
// their owned Milestones — nil if they have never enrolled at all (an owner
// who has never opened the website), per ADR-0005's "null, not a fabricated
// not_started" decision for get_milestone.
func (s *Service) agentProgressForOwned(ctx context.Context, learnerID, roadmapID, milestoneID string) (*MilestoneProgressView, error) {
	_, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	progress, err := s.progressByMilestone(ctx, learnerID, roadmapID)
	if err != nil {
		return nil, err
	}
	v := progressView(progress[milestoneID])
	return &v, nil
}

// agentProgressForPinned is the pinned-side counterpart of
// agentProgressForOwned — access.enrollmentID is nil for a Learner who has
// viewed a share link but never enrolled.
func (s *Service) agentProgressForPinned(ctx context.Context, access roadmapAccess, milestoneID string) (*MilestoneProgressView, error) {
	if access.enrollmentID == nil {
		return nil, nil
	}
	progress, err := s.progressByPublishedMilestone(ctx, access.enrollmentID, access.publishedVersionID)
	if err != nil {
		return nil, err
	}
	v := progressView(progress[milestoneID])
	return &v, nil
}

// GetQuizForAgent reads a Milestone's Quiz with its answer key and revision
// included — unlike GetQuiz (learning.go), which strips the key for the
// Learner's browser. Works owned or pinned via sharing, reusing the same
// milestoneAccessFor/quizForAccess resolution GetQuiz and GetAttemptDetail
// already do. Revision is nil for a Published (pinned) Quiz, which has no
// revision concept.
func (s *Service) GetQuizForAgent(ctx context.Context, learnerID, roadmapID, milestoneID string) (AgentQuizView, error) {
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return AgentQuizView{}, err
	}
	quiz, err := s.quizForAccess(ctx, ma.access, milestoneID)
	if err != nil {
		return AgentQuizView{}, notFound(err, fmt.Sprintf("Milestone %s has no Quiz.", milestoneID))
	}
	if !ma.access.owned {
		return newAgentQuizView(quiz, nil), nil
	}
	revision := quiz.Revision
	return newAgentQuizView(quiz, &revision), nil
}

// GetMilestonesForAgent is the bulk read backing get_milestones: the same
// per-Milestone shape as GetMilestoneForAgent, repeated, capped at
// domain.MaxMilestonesPerRoadmap entries — no single Roadmap could ever need
// more in one call.
func (s *Service) GetMilestonesForAgent(ctx context.Context, learnerID, roadmapID string, milestoneIDs []string) ([]AgentMilestoneDetail, error) {
	if len(milestoneIDs) > domain.MaxMilestonesPerRoadmap {
		return nil, s.reject(ctx, learnerID, ToolGetMilestones, &domain.Rejection{
			Rule: domain.RuleBulkMilestoneLimit,
			Message: fmt.Sprintf("You asked for %d Milestones; get_milestones returns at most %d in one call, matching the most a Roadmap can ever hold. Split the request.",
				len(milestoneIDs), domain.MaxMilestonesPerRoadmap),
			Detail: map[string]any{"count": len(milestoneIDs), "max": domain.MaxMilestonesPerRoadmap},
		})
	}
	out := make([]AgentMilestoneDetail, 0, len(milestoneIDs))
	for _, id := range milestoneIDs {
		d, err := s.GetMilestoneForAgent(ctx, learnerID, roadmapID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}
