package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// ForkRoadmap creates a new, live, editable Roadmap for learnerID, seeded from
// one Published Version — the copy-on-write Fork of ADR-0002. It keeps no tie
// to the original beyond forked_from: content is copied, not referenced, so
// the owner going on to edit or delete their Draft cannot touch the Fork.
// Call inside InTx — the Roadmap and its content have to land together.
func (s *Store) ForkRoadmap(ctx context.Context, learnerID, originalRoadmapID, publishedVersionID string) (domain.Roadmap, error) {
	pv, err := s.GetPublishedVersion(ctx, publishedVersionID)
	if err != nil {
		return domain.Roadmap{}, err
	}

	const insertRoadmap = `
insert into roadmaps (owner_id, title, goal, forked_from) values ($1::uuid, $2, $3, $4::uuid)
returning ` + roadmapColumns

	var r domain.Roadmap
	if err := s.db.QueryRow(ctx, insertRoadmap, learnerID, pv.Title, pv.Goal, originalRoadmapID).
		Scan(&r.ID, &r.OwnerID, &r.Title, &r.Goal, &r.ForkedFrom, &r.DeletedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return domain.Roadmap{}, fmt.Errorf("inserting forked roadmap: %w", err)
	}

	milestones, err := s.ListPublishedMilestones(ctx, publishedVersionID)
	if err != nil {
		return domain.Roadmap{}, err
	}
	for _, pm := range milestones {
		full, err := s.GetPublishedMilestone(ctx, publishedVersionID, pm.ID)
		if err != nil {
			return domain.Roadmap{}, err
		}
		in := domain.MilestoneInput{Title: full.Title, Body: full.Body}
		for _, ref := range full.References {
			in.References = append(in.References, domain.ReferenceInput{URL: ref.URL, Title: ref.Title})
		}
		if full.HasQuiz {
			quiz, err := s.PublishedQuizForMilestone(ctx, pm.ID)
			if err != nil {
				return domain.Roadmap{}, err
			}
			qi := &domain.QuizInput{}
			for _, q := range quiz.Questions {
				question := domain.QuestionInput{
					QuestionType: q.QuestionType, Prompt: q.Prompt,
					AcceptedAnswers: q.AcceptedAnswers, Explanation: q.Explanation,
				}
				for _, c := range q.Choices {
					question.Choices = append(question.Choices, domain.ChoiceInput{Body: c.Body, IsCorrect: c.IsCorrect})
				}
				qi.Questions = append(qi.Questions, question)
			}
			in.Quiz = qi
		}
		if _, err := s.InsertMilestone(ctx, r.ID, pm.Ordinal, in); err != nil {
			return domain.Roadmap{}, err
		}
	}
	return r, nil
}

// MilestoneIDAtSameOrdinal resolves a Published Milestone id to the live
// Milestone id at the same position in a Fork.
//
// A pinned Learner's Agent only ever holds Published Milestone ids — see
// docs/api-contract.md, "Read paths stay on the same URLs" — but the instant
// LockOrFork creates a Fork, the Agent's next call needs to land on a live
// Milestone instead. ForkRoadmap copies each Published Milestone into the
// Fork at the exact ordinal it read at publish time, so ordinal is the only
// stable bridge between the two ids.
func (s *Store) MilestoneIDAtSameOrdinal(ctx context.Context, publishedMilestoneID, forkRoadmapID string) (string, error) {
	var ordinal int
	err := s.db.QueryRow(ctx,
		`select ordinal from published_milestones where id = $1::uuid`, publishedMilestoneID).Scan(&ordinal)
	if noRows(err) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("reading published milestone ordinal: %w", err)
	}

	var milestoneID string
	err = s.db.QueryRow(ctx,
		`select id::text from milestones where roadmap_id = $1::uuid and ordinal = $2`,
		forkRoadmapID, ordinal).Scan(&milestoneID)
	if noRows(err) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolving forked milestone id: %w", err)
	}
	return milestoneID, nil
}

// LockOrFork is the chokepoint every authoring write locks through instead of
// LockRoadmap. An owner locks their Draft exactly as before. A non-owner with
// a pinned Enrollment on roadmapID gets a fresh Fork instead — created here,
// with forked reporting true so the caller returns the Fork's id rather than
// the one it was asked to edit. Anyone else — no access at all — gets
// ErrNotFound, the same answer LockRoadmap alone always gave a non-owner.
func (s *Store) LockOrFork(ctx context.Context, learnerID, roadmapID string) (domain.Roadmap, bool, error) {
	r, err := s.LockRoadmap(ctx, learnerID, roadmapID)
	if err == nil {
		return r, false, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return domain.Roadmap{}, false, err
	}

	enrollment, found, err := s.FindEnrollment(ctx, learnerID, roadmapID)
	if err != nil {
		return domain.Roadmap{}, false, err
	}
	if !found || enrollment.PublishedVersionID == nil {
		return domain.Roadmap{}, false, ErrNotFound
	}

	forked, err := s.ForkRoadmap(ctx, learnerID, roadmapID, *enrollment.PublishedVersionID)
	if err != nil {
		return domain.Roadmap{}, false, err
	}
	return forked, true, nil
}
