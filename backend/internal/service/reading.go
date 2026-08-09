package service

import (
	"context"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// ListRoadmaps returns the Learner's Roadmaps with a progress summary.
func (s *Service) ListRoadmaps(ctx context.Context, learnerID string) ([]RoadmapSummary, error) {
	rows, err := s.store.ListRoadmaps(ctx, learnerID)
	if err != nil {
		return nil, err
	}
	out := make([]RoadmapSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, RoadmapSummary{
			ID: r.ID, Title: r.Title, Goal: r.Goal,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			MilestoneCount: r.MilestoneCount, CompletedCount: r.CompletedCount,
			InProgressCount: r.InProgressCount, AverageConfidence: r.AverageConfidence,
			AttemptCount: r.AttemptCount, LastActivityAt: r.LastActivityAt,
		})
	}
	return out, nil
}

// GetRoadmap reads one Roadmap with its Milestones and the Learner's progress.
func (s *Service) GetRoadmap(ctx context.Context, learnerID, roadmapID string) (RoadmapDetail, error) {
	roadmap, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID)
	if err != nil {
		return RoadmapDetail{}, notFound(err, roadmapMissing(roadmapID))
	}
	milestones, err := s.store.ListMilestones(ctx, roadmapID)
	if err != nil {
		return RoadmapDetail{}, err
	}
	progress, err := s.progressByMilestone(ctx, learnerID, roadmapID)
	if err != nil {
		return RoadmapDetail{}, err
	}
	enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return RoadmapDetail{}, err
	}

	out := RoadmapDetail{
		ID: roadmap.ID, Title: roadmap.Title, Goal: roadmap.Goal,
		CreatedAt: roadmap.CreatedAt, UpdatedAt: roadmap.UpdatedAt,
		Milestones: make([]MilestoneListItem, 0, len(milestones)),
	}
	if found {
		out.Enrollment = &EnrollmentView{
			ID: enrollment.ID, RoadmapID: enrollment.RoadmapID,
			StartedAt: enrollment.StartedAt, LastResetAt: enrollment.LastResetAt,
		}
	}
	for _, m := range milestones {
		p := progress[m.ID]
		item := MilestoneListItem{
			ID: m.ID, Ordinal: m.Ordinal, Title: m.Title,
			HasQuiz: m.HasQuiz, ReferenceCount: m.ReferenceCount,
			Progress: progressView(p),
		}
		if m.HasQuiz {
			item.Quiz = &MilestoneQuizSummary{
				AttemptCount: p.AttemptCount, LatestScore: p.LatestScore,
				BestScore: p.BestScore, QuestionCount: p.QuestionCount,
				LastAttemptAt: p.LastAttemptAt,
			}
		}
		out.Milestones = append(out.Milestones, item)
	}
	return out, nil
}

func progressView(p domain.MilestoneProgress) MilestoneProgressView {
	status := p.Status
	if status == "" {
		status = domain.StatusNotStarted
	}
	return MilestoneProgressView{Status: status, Confidence: p.Confidence, CompletedAt: p.CompletedAt}
}

func (s *Service) progressByMilestone(ctx context.Context, learnerID, roadmapID string) (map[string]domain.MilestoneProgress, error) {
	rows, err := s.store.ProgressForRoadmap(ctx, learnerID, roadmapID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.MilestoneProgress, len(rows))
	for _, p := range rows {
		out[p.MilestoneID] = p
	}
	return out, nil
}

// GetMilestone reads one Milestone of one of the Learner's Roadmaps, with its
// material and its References.
func (s *Service) GetMilestone(ctx context.Context, learnerID, roadmapID, milestoneID string) (MilestoneDetail, error) {
	roadmap, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID)
	if err != nil {
		return MilestoneDetail{}, notFound(err, roadmapMissing(roadmapID))
	}
	m, err := s.store.GetMilestone(ctx, roadmapID, milestoneID)
	if err != nil {
		return MilestoneDetail{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	progress, err := s.progressByMilestone(ctx, learnerID, roadmapID)
	if err != nil {
		return MilestoneDetail{}, err
	}
	order, err := s.store.MilestoneIDsInOrder(ctx, roadmapID)
	if err != nil {
		return MilestoneDetail{}, err
	}

	out := MilestoneDetail{
		ID: m.ID, RoadmapID: roadmap.ID, RoadmapTitle: roadmap.Title,
		Ordinal: m.Ordinal, Title: m.Title, Body: m.Body, HasQuiz: m.HasQuiz,
		References: make([]ReferenceView, 0, len(m.References)),
		Progress:   progressView(progress[milestoneID]),
	}
	for _, r := range m.References {
		out.References = append(out.References, ReferenceView{ID: r.ID, Ordinal: r.Ordinal, URL: r.URL, Title: r.Title})
	}
	for i, id := range order {
		if id != milestoneID {
			continue
		}
		if i > 0 {
			out.PreviousMilestoneID = &order[i-1]
		}
		if i+1 < len(order) {
			out.NextMilestoneID = &order[i+1]
		}
	}
	return out, nil
}

// DeleteRoadmap soft-deletes a Roadmap: it disappears from its owner's list
// but nothing is erased, because an Enrollment outlives deletion.
func (s *Service) DeleteRoadmap(ctx context.Context, learnerID, roadmapID string) error {
	err := s.store.SoftDeleteRoadmap(ctx, learnerID, roadmapID)
	return notFound(err, roadmapMissing(roadmapID))
}

// ---------------------------------------------------------------- progress

// MilestoneProgressLine is one Milestone's line of the Agent's get_progress:
// status, Confidence, latest and best mark, attempt count, last attempt time.
// Deliberately small — the per-question answers cost a second call.
type MilestoneProgressLine struct {
	MilestoneID   string     `json:"milestone_id"`
	Ordinal       int        `json:"ordinal"`
	Title         string     `json:"title"`
	HasQuiz       bool       `json:"has_quiz"`
	Status        string     `json:"status"`
	Confidence    *int       `json:"confidence"`
	CompletedAt   *time.Time `json:"completed_at"`
	LatestScore   *int       `json:"latest_score"`
	BestScore     *int       `json:"best_score"`
	QuestionCount *int       `json:"question_count"`
	AttemptCount  int        `json:"attempt_count"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
}

// A ProgressReport is one Roadmap's progress, Milestone by Milestone.
type ProgressReport struct {
	RoadmapID  string                  `json:"roadmap_id"`
	Title      string                  `json:"title"`
	Goal       string                  `json:"goal"`
	Milestones []MilestoneProgressLine `json:"milestones"`
}

// GetProgress reads the Learner's progress through one Roadmap.
func (s *Service) GetProgress(ctx context.Context, learnerID, roadmapID string) (ProgressReport, error) {
	roadmap, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID)
	if err != nil {
		return ProgressReport{}, notFound(err, roadmapMissing(roadmapID))
	}
	milestones, err := s.store.ListMilestones(ctx, roadmapID)
	if err != nil {
		return ProgressReport{}, err
	}
	progress, err := s.progressByMilestone(ctx, learnerID, roadmapID)
	if err != nil {
		return ProgressReport{}, err
	}

	report := ProgressReport{
		RoadmapID: roadmap.ID, Title: roadmap.Title, Goal: roadmap.Goal,
		Milestones: []MilestoneProgressLine{},
	}
	for _, m := range milestones {
		p := progress[m.ID]
		if p.Status == "" {
			p.Status = domain.StatusNotStarted
		}
		report.Milestones = append(report.Milestones, MilestoneProgressLine{
			MilestoneID: m.ID, Ordinal: m.Ordinal, Title: m.Title, HasQuiz: m.HasQuiz,
			Status: p.Status, Confidence: p.Confidence, CompletedAt: p.CompletedAt,
			LatestScore: p.LatestScore, BestScore: p.BestScore, QuestionCount: p.QuestionCount,
			AttemptCount: p.AttemptCount, LastAttemptAt: p.LastAttemptAt,
		})
	}
	return report, nil
}

// ---------------------------------------------------------------- attempts

// An AgentAttemptAnswer is one answer of a past Attempt as the Agent reads it.
// It carries the prompt as it read at the time, so an Attempt made before a
// Quiz rewrite still makes sense.
type AgentAttemptAnswer struct {
	Ordinal        int    `json:"ordinal"`
	QuestionPrompt string `json:"question_prompt"`
	AnswerBody     string `json:"answer_body"`
	IsCorrect      bool   `json:"is_correct"`
	CorrectAnswer  string `json:"correct_answer"`
}

// An AgentAttempt is one past Attempt as the Agent reads it.
type AgentAttempt struct {
	AttemptID     string               `json:"attempt_id"`
	CorrectCount  int                  `json:"correct_count"`
	QuestionCount int                  `json:"question_count"`
	SubmittedAt   time.Time            `json:"submitted_at"`
	Answers       []AgentAttemptAnswer `json:"answers"`
}

// An AttemptDetail is the Attempt history for one Milestone, per question.
type AttemptDetail struct {
	RoadmapID   string         `json:"roadmap_id"`
	MilestoneID string         `json:"milestone_id"`
	Title       string         `json:"title"`
	Attempts    []AgentAttempt `json:"attempts"`
}

// DefaultAttemptLimit bounds an Attempt history read. Retakes are unlimited,
// so the history is unbounded and both callers page implicitly by recency.
const DefaultAttemptLimit = 20

// GetAttemptDetail reads the per-question answers for one Milestone.
//
// This is the only way to see which specific answers were wrong, which is why
// it is a separate call from get_progress: an Agent fetches it only where
// marks or Confidence are low.
func (s *Service) GetAttemptDetail(ctx context.Context, learnerID, roadmapID, milestoneID string, limit int) (AttemptDetail, error) {
	limit = boundLimit(limit)
	m, err := s.milestoneOfOwnedRoadmap(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return AttemptDetail{}, err
	}

	detail := AttemptDetail{RoadmapID: roadmapID, MilestoneID: milestoneID, Title: m.Title, Attempts: []AgentAttempt{}}
	enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return AttemptDetail{}, err
	}
	if !found {
		return detail, nil
	}
	records, err := s.store.ListAttemptsWithAnswers(ctx, enrollment.ID, milestoneID, limit)
	if err != nil {
		return AttemptDetail{}, err
	}
	for _, rec := range records {
		line := AgentAttempt{
			AttemptID: rec.ID, CorrectCount: rec.CorrectCount,
			QuestionCount: rec.QuestionCount, SubmittedAt: rec.SubmittedAt,
			Answers: []AgentAttemptAnswer{},
		}
		for _, a := range rec.Answers {
			line.Answers = append(line.Answers, AgentAttemptAnswer{
				Ordinal: a.Ordinal, QuestionPrompt: a.QuestionPrompt,
				AnswerBody: a.AnswerBody, IsCorrect: a.IsCorrect, CorrectAnswer: a.CorrectAnswer,
			})
		}
		detail.Attempts = append(detail.Attempts, line)
	}
	return detail, nil
}

// ListAttempts returns the Learner's Attempt history for one Milestone as
// counts only. The per-question detail is one Attempt at a time.
func (s *Service) ListAttempts(ctx context.Context, learnerID, roadmapID, milestoneID string, limit int) ([]AttemptSummary, error) {
	limit = boundLimit(limit)
	if _, err := s.milestoneOfOwnedRoadmap(ctx, learnerID, roadmapID, milestoneID); err != nil {
		return nil, err
	}
	out := []AttemptSummary{}
	enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil || !found {
		return out, err
	}
	records, err := s.store.ListAttempts(ctx, enrollment.ID, milestoneID, limit)
	if err != nil {
		return nil, err
	}
	for _, rec := range records {
		out = append(out, AttemptSummary{
			AttemptID: rec.ID, CorrectCount: rec.CorrectCount,
			QuestionCount: rec.QuestionCount, SubmittedAt: rec.SubmittedAt,
		})
	}
	return out, nil
}

func boundLimit(limit int) int {
	if limit <= 0 || limit > 100 {
		return DefaultAttemptLimit
	}
	return limit
}

func (s *Service) milestoneOfOwnedRoadmap(ctx context.Context, learnerID, roadmapID, milestoneID string) (domain.Milestone, error) {
	if _, err := s.store.RoadmapOwnedBy(ctx, learnerID, roadmapID); err != nil {
		return domain.Milestone{}, notFound(err, roadmapMissing(roadmapID))
	}
	m, err := s.store.GetMilestone(ctx, roadmapID, milestoneID)
	if err != nil {
		return domain.Milestone{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	return m, nil
}

// ---------------------------------------------------------------- learner

// Learner reads the calling Learner in the contract's shape.
func (s *Service) Learner(ctx context.Context, learnerID string) (LearnerView, error) {
	l, err := s.store.GetLearner(ctx, learnerID)
	if err != nil {
		return LearnerView{}, notFound(err, "This Learner no longer exists.")
	}
	return NewLearnerView(l), nil
}

// NewLearnerView projects a Learner onto the contract's `Learner` shape.
func NewLearnerView(l domain.Learner) LearnerView {
	view := LearnerView{ID: l.ID, CreatedAt: l.CreatedAt}
	if l.Email != "" {
		email := l.Email
		view.Email = &email
	}
	return view
}

// AgentConnection reads whether the Learner's Agent has ever reached us.
func (s *Service) AgentConnection(ctx context.Context, learnerID string) (ConnectionStatusView, error) {
	c, err := s.store.AgentConnectionFor(ctx, learnerID)
	if err != nil {
		return ConnectionStatusView{}, notFound(err, "This Learner no longer exists.")
	}
	return newConnectionStatusView(c), nil
}

func newConnectionStatusView(c store.AgentConnection) ConnectionStatusView {
	v := ConnectionStatusView{Connected: c.LastSeenAt != nil, LastSeenAt: c.LastSeenAt}
	if c.ClientName != "" {
		name := c.ClientName
		v.ClientName = &name
	}
	return v
}
