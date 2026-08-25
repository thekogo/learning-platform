package service

import (
	"context"
	"time"

	"github.com/thekogo/learning-platform/backend/internal/apierr"
	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/store"
)

// ListRoadmaps returns the Learner's Roadmaps with a progress summary: both
// the ones they own and the ones they are pinned to via sharing.
func (s *Service) ListRoadmaps(ctx context.Context, learnerID string) ([]RoadmapSummary, error) {
	rows, err := s.store.ListRoadmaps(ctx, learnerID)
	if err != nil {
		return nil, err
	}
	out := make([]RoadmapSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, RoadmapSummary{
			ID: r.ID, Title: r.Title, Goal: r.Goal, Owned: r.Owned, ForkedFrom: r.ForkedFrom,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			MilestoneCount: r.MilestoneCount, CompletedCount: r.CompletedCount,
			InProgressCount: r.InProgressCount, AverageConfidence: r.AverageConfidence,
			AttemptCount: r.AttemptCount, LastActivityAt: r.LastActivityAt,
		})
	}
	return out, nil
}

// GetRoadmap reads one Roadmap the Learner is tracking — owned, or pinned via
// an Enrollment on a share — with its Milestones and their progress. A
// Roadmap merely seen through a share link but never enrolled in is not
// "tracked" yet; that preview lives at GetSharedRoadmap instead.
func (s *Service) GetRoadmap(ctx context.Context, learnerID, roadmapID string) (RoadmapDetail, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return RoadmapDetail{}, notFound(err, roadmapMissing(roadmapID))
	}
	if !access.owned && access.enrollmentID == nil {
		return RoadmapDetail{}, apierr.NotFound(roadmapMissing(roadmapID))
	}

	if access.owned {
		roadmap := access.roadmap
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
			Owned: true, ForkedFrom: roadmap.ForkedFrom,
			CreatedAt: roadmap.CreatedAt, UpdatedAt: roadmap.UpdatedAt,
			Milestones: milestoneListItems(milestones, progress),
		}
		if found {
			out.Enrollment = enrollmentView(enrollment)
		}
		return out, nil
	}

	pv, err := s.store.GetPublishedVersion(ctx, access.publishedVersionID)
	if err != nil {
		return RoadmapDetail{}, notFound(err, roadmapMissing(roadmapID))
	}
	milestones, err := s.store.ListPublishedMilestones(ctx, access.publishedVersionID)
	if err != nil {
		return RoadmapDetail{}, err
	}
	progress, err := s.progressByPublishedMilestone(ctx, access.enrollmentID, access.publishedVersionID)
	if err != nil {
		return RoadmapDetail{}, err
	}
	enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return RoadmapDetail{}, err
	}
	out := RoadmapDetail{
		ID: roadmapID, Title: pv.Title, Goal: pv.Goal, Owned: false,
		CreatedAt: pv.PublishedAt, UpdatedAt: pv.PublishedAt,
		Milestones: publishedMilestoneListItems(milestones, progress),
	}
	if found {
		out.Enrollment = enrollmentView(enrollment)
	}
	return out, nil
}

func enrollmentView(e store.Enrollment) *EnrollmentView {
	return &EnrollmentView{ID: e.ID, RoadmapID: e.RoadmapID, StartedAt: e.StartedAt, LastResetAt: e.LastResetAt}
}

func milestoneListItems(milestones []domain.Milestone, progress map[string]domain.MilestoneProgress) []MilestoneListItem {
	out := make([]MilestoneListItem, 0, len(milestones))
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
		out = append(out, item)
	}
	return out
}

func publishedMilestoneListItems(milestones []domain.PublishedMilestone, progress map[string]domain.MilestoneProgress) []MilestoneListItem {
	out := make([]MilestoneListItem, 0, len(milestones))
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
		out = append(out, item)
	}
	return out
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

// progressByPublishedMilestone is the pinned-side counterpart of
// progressByMilestone. enrollmentID is nil for a Learner who has viewed a
// share link but never enrolled — every Milestone still comes back, unrated.
func (s *Service) progressByPublishedMilestone(ctx context.Context, enrollmentID *string, publishedVersionID string) (map[string]domain.MilestoneProgress, error) {
	rows, err := s.store.PublishedProgressForRoadmap(ctx, enrollmentID, publishedVersionID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.MilestoneProgress, len(rows))
	for _, p := range rows {
		out[p.MilestoneID] = p
	}
	return out, nil
}

// GetMilestone reads one Milestone of a Roadmap the Learner is tracking, with
// its material and its References — owned, or pinned via sharing.
func (s *Service) GetMilestone(ctx context.Context, learnerID, roadmapID, milestoneID string) (MilestoneDetail, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return MilestoneDetail{}, notFound(err, roadmapMissing(roadmapID))
	}

	if access.owned {
		roadmap := access.roadmap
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
		return newMilestoneDetail(m.ID, roadmap.ID, roadmap.Title, m.Ordinal, m.Title, m.Body,
			m.HasQuiz, m.References, progress[milestoneID], order, m.Revision, true), nil
	}

	m, err := s.store.GetPublishedMilestone(ctx, access.publishedVersionID, milestoneID)
	if err != nil {
		return MilestoneDetail{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	pv, err := s.store.GetPublishedVersion(ctx, access.publishedVersionID)
	if err != nil {
		return MilestoneDetail{}, err
	}
	progress, err := s.progressByPublishedMilestone(ctx, access.enrollmentID, access.publishedVersionID)
	if err != nil {
		return MilestoneDetail{}, err
	}
	pubMilestones, err := s.store.ListPublishedMilestones(ctx, access.publishedVersionID)
	if err != nil {
		return MilestoneDetail{}, err
	}
	order := make([]string, len(pubMilestones))
	for i, pm := range pubMilestones {
		order[i] = pm.ID
	}
	return newMilestoneDetail(m.ID, roadmapID, pv.Title, m.Ordinal, m.Title, m.Body,
		m.HasQuiz, m.References, progress[milestoneID], order, 0, false), nil
}

func newMilestoneDetail(milestoneID, roadmapID, roadmapTitle string, ordinal int, title, body string,
	hasQuiz bool, refs []domain.Reference, progress domain.MilestoneProgress, order []string,
	revision int, isOwner bool) MilestoneDetail {
	out := MilestoneDetail{
		ID: milestoneID, RoadmapID: roadmapID, RoadmapTitle: roadmapTitle,
		Ordinal: ordinal, Title: title, Body: body, HasQuiz: hasQuiz,
		References: make([]ReferenceView, 0, len(refs)),
		Progress:   progressView(progress),
		Revision:   revision, IsOwner: isOwner,
	}
	for _, r := range refs {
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
	return out
}

// DeleteRoadmap soft-deletes a Roadmap: it disappears from its owner's list
// but nothing is erased, because an Enrollment outlives deletion. Owner only —
// a Fork is how a non-owner "leaves" what they were pinned to.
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

// GetProgress reads the Learner's progress through one Roadmap they are
// tracking — owned, or pinned via sharing.
func (s *Service) GetProgress(ctx context.Context, learnerID, roadmapID string) (ProgressReport, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return ProgressReport{}, notFound(err, roadmapMissing(roadmapID))
	}

	if access.owned {
		roadmap := access.roadmap
		milestones, err := s.store.ListMilestones(ctx, roadmapID)
		if err != nil {
			return ProgressReport{}, err
		}
		progress, err := s.progressByMilestone(ctx, learnerID, roadmapID)
		if err != nil {
			return ProgressReport{}, err
		}
		report := ProgressReport{RoadmapID: roadmap.ID, Title: roadmap.Title, Goal: roadmap.Goal, Milestones: []MilestoneProgressLine{}}
		for _, m := range milestones {
			report.Milestones = append(report.Milestones, progressLine(m.ID, m.Ordinal, m.Title, m.HasQuiz, progress[m.ID]))
		}
		return report, nil
	}

	pv, err := s.store.GetPublishedVersion(ctx, access.publishedVersionID)
	if err != nil {
		return ProgressReport{}, notFound(err, roadmapMissing(roadmapID))
	}
	milestones, err := s.store.ListPublishedMilestones(ctx, access.publishedVersionID)
	if err != nil {
		return ProgressReport{}, err
	}
	progress, err := s.progressByPublishedMilestone(ctx, access.enrollmentID, access.publishedVersionID)
	if err != nil {
		return ProgressReport{}, err
	}
	report := ProgressReport{RoadmapID: roadmapID, Title: pv.Title, Goal: pv.Goal, Milestones: []MilestoneProgressLine{}}
	for _, m := range milestones {
		report.Milestones = append(report.Milestones, progressLine(m.ID, m.Ordinal, m.Title, m.HasQuiz, progress[m.ID]))
	}
	return report, nil
}

func progressLine(milestoneID string, ordinal int, title string, hasQuiz bool, p domain.MilestoneProgress) MilestoneProgressLine {
	if p.Status == "" {
		p.Status = domain.StatusNotStarted
	}
	return MilestoneProgressLine{
		MilestoneID: milestoneID, Ordinal: ordinal, Title: title, HasQuiz: hasQuiz,
		Status: p.Status, Confidence: p.Confidence, CompletedAt: p.CompletedAt,
		LatestScore: p.LatestScore, BestScore: p.BestScore, QuestionCount: p.QuestionCount,
		AttemptCount: p.AttemptCount, LastAttemptAt: p.LastAttemptAt,
	}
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

func attemptsFromRecords(records []store.AttemptRecord) []AgentAttempt {
	out := make([]AgentAttempt, 0, len(records))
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
		out = append(out, line)
	}
	return out
}

func summariesFromRecords(records []store.AttemptRecord) []AttemptSummary {
	out := make([]AttemptSummary, 0, len(records))
	for _, rec := range records {
		out = append(out, AttemptSummary{
			AttemptID: rec.ID, CorrectCount: rec.CorrectCount,
			QuestionCount: rec.QuestionCount, SubmittedAt: rec.SubmittedAt,
		})
	}
	return out
}

// GetAttemptDetail reads the per-question answers for one Milestone of a
// Roadmap the Learner is tracking — owned, or pinned via sharing.
//
// This is the only way to see which specific answers were wrong, which is why
// it is a separate call from get_progress: an Agent fetches it only where
// marks or Confidence are low.
func (s *Service) GetAttemptDetail(ctx context.Context, learnerID, roadmapID, milestoneID string, limit int) (AttemptDetail, error) {
	limit = boundLimit(limit)
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return AttemptDetail{}, err
	}

	detail := AttemptDetail{RoadmapID: roadmapID, MilestoneID: milestoneID, Title: ma.title, Attempts: []AgentAttempt{}}
	if ma.access.owned {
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
		detail.Attempts = attemptsFromRecords(records)
		return detail, nil
	}
	if ma.access.enrollmentID == nil {
		return detail, nil
	}
	records, err := s.store.ListPublishedAttemptsWithAnswers(ctx, *ma.access.enrollmentID, milestoneID, limit)
	if err != nil {
		return AttemptDetail{}, err
	}
	detail.Attempts = attemptsFromRecords(records)
	return detail, nil
}

// ListAttempts returns the Learner's Attempt history for one Milestone as
// counts only. The per-question detail is one Attempt at a time.
func (s *Service) ListAttempts(ctx context.Context, learnerID, roadmapID, milestoneID string, limit int) ([]AttemptSummary, error) {
	limit = boundLimit(limit)
	ma, err := s.milestoneAccessFor(ctx, learnerID, roadmapID, milestoneID)
	if err != nil {
		return nil, err
	}
	out := []AttemptSummary{}
	if ma.access.owned {
		enrollment, found, err := s.store.FindEnrollment(ctx, learnerID, roadmapID)
		if err != nil || !found {
			return out, err
		}
		records, err := s.store.ListAttempts(ctx, enrollment.ID, milestoneID, limit)
		if err != nil {
			return nil, err
		}
		return summariesFromRecords(records), nil
	}
	if ma.access.enrollmentID == nil {
		return out, nil
	}
	records, err := s.store.ListPublishedAttempts(ctx, *ma.access.enrollmentID, milestoneID, limit)
	if err != nil {
		return nil, err
	}
	return summariesFromRecords(records), nil
}

func boundLimit(limit int) int {
	if limit <= 0 || limit > 100 {
		return DefaultAttemptLimit
	}
	return limit
}

// milestoneAccess is one Milestone reached through resolveAccess: either the
// owner's live Milestone or a pinned Learner's Published Milestone.
type milestoneAccess struct {
	access roadmapAccess
	title  string
}

func (s *Service) milestoneAccessFor(ctx context.Context, learnerID, roadmapID, milestoneID string) (milestoneAccess, error) {
	access, err := s.resolveAccess(ctx, learnerID, roadmapID)
	if err != nil {
		return milestoneAccess{}, notFound(err, roadmapMissing(roadmapID))
	}
	if access.owned {
		m, err := s.store.GetMilestone(ctx, roadmapID, milestoneID)
		if err != nil {
			return milestoneAccess{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
		}
		return milestoneAccess{access: access, title: m.Title}, nil
	}
	m, err := s.store.GetPublishedMilestone(ctx, access.publishedVersionID, milestoneID)
	if err != nil {
		return milestoneAccess{}, notFound(err, milestoneMissing(milestoneID, roadmapID))
	}
	return milestoneAccess{access: access, title: m.Title}, nil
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
