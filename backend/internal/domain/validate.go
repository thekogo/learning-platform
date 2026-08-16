package domain

import (
	"fmt"
	"net/url"
	"strings"
)

// Bounds from docs/api-contract.md, "Validation, server-side". They are
// deliberately loose — except MinReferencesPerMilestone, which is the only
// real defence against invented material and is never relaxed.
//
// The Milestone floor differs by phase, and the difference is deliberate. A
// Roadmap must be *born* with at least 3 Milestones, because a plan with two
// is not a plan. Once it exists the floor drops to 1, because the alternative
// is that a Roadmap created with exactly 3 can never have one deleted — the
// Agent would have to add before it could remove. The ceiling never moves.
const (
	MinMilestonesAtCreation   = 3
	MinMilestonesWhileEditing = 1
	MaxMilestonesPerRoadmap   = 30
	MaxMilestoneBodyBytes     = 20 * 1024
	MinReferencesPerMilestone = 1
	MinQuestionsPerQuiz       = 3
	MinChoicesPerQuestion     = 3
	MinAcceptedAnswers        = 1
)

// Rule names, written verbatim to validation_rejections.rule. They are the
// axis the rejection log is grouped by, so they are stable strings rather
// than message text.
const (
	RuleRoadmapTitleRequired       = "roadmap_title_required"
	RuleMilestoneCount             = "milestone_count"
	RuleMilestoneTitleRequired     = "milestone_title_required"
	RuleMilestoneBodySize          = "milestone_body_size"
	RuleMilestoneReferenceRequired = "milestone_reference_required"
	RuleReferenceURL               = "reference_url"
	RuleQuizQuestionCount          = "quiz_question_count"
	RuleQuestionType               = "question_type"
	RuleQuestionPromptRequired     = "question_prompt_required"
	RuleChoiceCount                = "choice_count"
	RuleCorrectChoiceCount         = "correct_choice_count"
	RuleAcceptedAnswerCount        = "accepted_answer_count"
	RuleMilestoneOrdinalSet        = "milestone_ordinal_set"
	RuleConfidenceRange            = "confidence_range"
	RuleStatusValue                = "status_value"

	// ADR-0005: partial-edit and merge tools.
	RuleHeadingNotFound       = "heading_not_found"
	RuleHeadingAmbiguous      = "heading_ambiguous"
	RuleMergeSourceMismatch   = "merge_source_mismatch"
	RuleMergeStrategyInvalid  = "merge_strategy_invalid"
	RuleBulkMilestoneLimit    = "bulk_milestone_limit"
	RuleAppendPositionInvalid = "append_position_invalid"
	RulePatchModeInvalid      = "patch_mode_invalid"
)

// A Rejection is a validation failure. Message is written for an Agent to act
// on: it names the offending item and says what to do about it. Detail is
// stored as JSON in validation_rejections so the log can be queried later.
type Rejection struct {
	Rule    string
	Message string
	Detail  map[string]any
}

func (r *Rejection) Error() string { return r.Message }

func reject(rule, message string, detail map[string]any) *Rejection {
	if detail == nil {
		detail = map[string]any{}
	}
	return &Rejection{Rule: rule, Message: message, Detail: detail}
}

// ValidateRoadmap checks a whole Roadmap submitted in one call.
func ValidateRoadmap(in RoadmapInput) *Rejection {
	if strings.TrimSpace(in.Title) == "" {
		return reject(RuleRoadmapTitleRequired,
			"A Roadmap needs a non-empty title. Set `title` to a short name for the goal, for example \"Rust ownership and borrowing\".",
			nil)
	}
	if err := ValidateMilestoneCountAtCreation(len(in.Milestones)); err != nil {
		return err
	}
	for i, m := range in.Milestones {
		if err := ValidateMilestone(i+1, m); err != nil {
			return err
		}
	}
	return nil
}

// ValidateMilestoneCountAtCreation enforces the 3–30 bound a Roadmap must
// satisfy to exist at all.
func ValidateMilestoneCountAtCreation(n int) *Rejection {
	if n < MinMilestonesAtCreation {
		return reject(RuleMilestoneCount,
			fmt.Sprintf("A new Roadmap must be created with between %d and %d Milestones; this one has %d. Add Milestones until there are at least %d. (Once the Roadmap exists you may delete down to %d.)",
				MinMilestonesAtCreation, MaxMilestonesPerRoadmap, n, MinMilestonesAtCreation, MinMilestonesWhileEditing),
			creationDetail(n))
	}
	return tooManyMilestones(n, creationDetail(n))
}

// ValidateMilestoneCountWhileEditing enforces the 1–30 bound on an existing
// Roadmap, checked after every mutation. The floor is 1 rather than 3 so that
// delete_milestone is usable on a Roadmap created at the minimum; a Roadmap
// with no Milestones at all is a Roadmap that should have been deleted.
func ValidateMilestoneCountWhileEditing(n int) *Rejection {
	if n < MinMilestonesWhileEditing {
		return reject(RuleMilestoneCount,
			fmt.Sprintf("A Roadmap must keep at least %d Milestone; this change would leave %d. Delete the Roadmap itself if the Learner is finished with the goal.",
				MinMilestonesWhileEditing, n),
			editingDetail(n))
	}
	return tooManyMilestones(n, editingDetail(n))
}

func tooManyMilestones(n int, detail map[string]any) *Rejection {
	if n <= MaxMilestonesPerRoadmap {
		return nil
	}
	return reject(RuleMilestoneCount,
		fmt.Sprintf("A Roadmap may have at most %d Milestones; this one would have %d. Split the goal across two Roadmaps, or merge Milestones that fit in one sitting.",
			MaxMilestonesPerRoadmap, n),
		detail)
}

// The rejection log groups by rule, so both phases share one rule name and
// record which bound they were held to in the detail. Otherwise "milestone
// count rejections are spiking" would not say which number was set wrong.
func creationDetail(n int) map[string]any {
	return map[string]any{"count": n, "min": MinMilestonesAtCreation, "max": MaxMilestonesPerRoadmap, "phase": "creation"}
}

func editingDetail(n int) map[string]any {
	return map[string]any{"count": n, "min": MinMilestonesWhileEditing, "max": MaxMilestonesPerRoadmap, "phase": "editing"}
}

// ValidateMilestone checks one Milestone. position is the 1-based place of the
// Milestone in the submission, used only to make the message locatable.
func ValidateMilestone(position int, m MilestoneInput) *Rejection {
	where := fmt.Sprintf("Milestone %d (%q)", position, m.Title)
	if strings.TrimSpace(m.Title) == "" {
		where = fmt.Sprintf("Milestone %d", position)
		return reject(RuleMilestoneTitleRequired,
			where+" has no title. Set `title` to a short name for what this sitting covers.",
			map[string]any{"position": position})
	}
	if n := len(m.Body); n > MaxMilestoneBodyBytes {
		return reject(RuleMilestoneBodySize,
			fmt.Sprintf("%s has a %d byte `body`; the limit is %d bytes. Move the detail into a Reference, or split the Milestone in two.",
				where, n, MaxMilestoneBodyBytes),
			map[string]any{"position": position, "bytes": n, "max_bytes": MaxMilestoneBodyBytes})
	}
	if err := ValidateReferences(where, m.References); err != nil {
		err.Detail["position"] = position
		return err
	}
	if m.Quiz != nil {
		if err := ValidateQuiz(where, *m.Quiz); err != nil {
			err.Detail["position"] = position
			return err
		}
	}
	return nil
}

// ValidateReferences enforces the anti-hallucination rule: every Milestone
// cites at least one Reference. where names the Milestone in the message.
func ValidateReferences(where string, refs []ReferenceInput) *Rejection {
	if len(refs) < MinReferencesPerMilestone {
		return reject(RuleMilestoneReferenceRequired,
			where+" cites no Reference. Every Milestone must cite at least one Reference — add a `references` entry pointing at an outside source you actually used. This rule is never relaxed; material with no source is not accepted.",
			map[string]any{"count": len(refs), "min": MinReferencesPerMilestone})
	}
	for i, r := range refs {
		u := strings.TrimSpace(r.URL)
		if u == "" {
			return reject(RuleReferenceURL,
				fmt.Sprintf("%s has a Reference at position %d with an empty `url`. Give the address of the outside source.", where, i+1),
				map[string]any{"reference_position": i + 1})
		}
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return reject(RuleReferenceURL,
				fmt.Sprintf("%s has a Reference at position %d whose `url` is %q. A Reference url must be an absolute http or https address, for example \"https://doc.rust-lang.org/book/ch04-01-what-is-ownership.html\".",
					where, i+1, r.URL),
				map[string]any{"reference_position": i + 1, "url": r.URL})
		}
	}
	return nil
}

// ValidateQuiz checks a whole Quiz. where names the Milestone it hangs off.
func ValidateQuiz(where string, q QuizInput) *Rejection {
	if len(q.Questions) < MinQuestionsPerQuiz {
		return reject(RuleQuizQuestionCount,
			fmt.Sprintf("%s has a Quiz with %d question(s); a Quiz needs at least %d. Add questions or leave the Quiz off entirely — a Quiz is optional, a short one is not.",
				where, len(q.Questions), MinQuestionsPerQuiz),
			map[string]any{"count": len(q.Questions), "min": MinQuestionsPerQuiz})
	}
	for i, question := range q.Questions {
		if err := validateQuestion(where, i+1, question); err != nil {
			return err
		}
	}
	return nil
}

// ValidateQuestion checks one Quiz question in isolation — the single-question
// counterpart of ValidateQuiz, for update_quiz_question, which edits one
// question at a time and so has no whole-Quiz question-count floor to enforce
// itself (that floor is checked separately, against the Quiz's stored count,
// before a delete is allowed to proceed).
func ValidateQuestion(where string, position int, q QuestionInput) *Rejection {
	return validateQuestion(where, position, q)
}

func validateQuestion(where string, position int, q QuestionInput) *Rejection {
	at := fmt.Sprintf("%s, Quiz question %d", where, position)
	if strings.TrimSpace(q.Prompt) == "" {
		return reject(RuleQuestionPromptRequired,
			at+" has an empty `prompt`. Every question needs the text the Learner reads.",
			map[string]any{"question_position": position})
	}
	switch q.QuestionType {
	case QuestionMultipleChoice:
		if len(q.AcceptedAnswers) > 0 {
			return reject(RuleQuestionType,
				at+" is multiple_choice but also carries `accepted_answers`. Use `choices` for multiple_choice and `accepted_answers` for short_answer, never both.",
				map[string]any{"question_position": position})
		}
		if len(q.Choices) < MinChoicesPerQuestion {
			return reject(RuleChoiceCount,
				fmt.Sprintf("%s has %d choice(s); a multiple_choice question needs at least %d — one correct answer and at least %d distractors.",
					at, len(q.Choices), MinChoicesPerQuestion, MinChoicesPerQuestion-1),
				map[string]any{"question_position": position, "count": len(q.Choices), "min": MinChoicesPerQuestion})
		}
		correct := 0
		for _, c := range q.Choices {
			if strings.TrimSpace(c.Body) == "" {
				return reject(RuleChoiceCount,
					at+" has a choice with an empty `body`. Every choice needs text.",
					map[string]any{"question_position": position})
			}
			if c.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			return reject(RuleCorrectChoiceCount,
				fmt.Sprintf("%s has %d choices marked `is_correct`; a multiple_choice question needs exactly one. The platform marks Quizzes without an Agent, so the key has to be unambiguous.",
					at, correct),
				map[string]any{"question_position": position, "correct_count": correct})
		}
	case QuestionShortAnswer:
		if len(q.Choices) > 0 {
			return reject(RuleQuestionType,
				at+" is short_answer but also carries `choices`. Use `accepted_answers` for short_answer and `choices` for multiple_choice, never both.",
				map[string]any{"question_position": position})
		}
		accepted := 0
		for _, a := range q.AcceptedAnswers {
			if strings.TrimSpace(a) != "" {
				accepted++
			}
		}
		if accepted < MinAcceptedAnswers {
			return reject(RuleAcceptedAnswerCount,
				fmt.Sprintf("%s is short_answer with %d usable `accepted_answers`; it needs at least %d. Answers are compared trimmed and case-insensitively, so list every spelling you would accept.",
					at, accepted, MinAcceptedAnswers),
				map[string]any{"question_position": position, "count": accepted, "min": MinAcceptedAnswers})
		}
	default:
		return reject(RuleQuestionType,
			fmt.Sprintf("%s has `question_type` %q. It must be %q or %q — open-ended questions are not supported, because the platform marks Quizzes itself.",
				at, q.QuestionType, QuestionMultipleChoice, QuestionShortAnswer),
			map[string]any{"question_position": position, "question_type": q.QuestionType})
	}
	return nil
}

// ValidateConfidence checks a Learner's self-reported Confidence rating.
func ValidateConfidence(c *int) *Rejection {
	if c == nil {
		return nil
	}
	if *c < 1 || *c > 5 {
		return reject(RuleConfidenceRange,
			fmt.Sprintf("Confidence is %d; it must be between 1 and 5, or omitted to leave it unrated.", *c),
			map[string]any{"confidence": *c})
	}
	return nil
}

// ValidateStatus checks a Milestone progress status.
func ValidateStatus(s string) *Rejection {
	switch s {
	case StatusNotStarted, StatusInProgress, StatusDone:
		return nil
	}
	return reject(RuleStatusValue,
		fmt.Sprintf("Status is %q; it must be one of %q, %q or %q.", s, StatusNotStarted, StatusInProgress, StatusDone),
		map[string]any{"status": s})
}

// ValidateOrdinalSet checks that a reorder covers every Milestone of the
// Roadmap exactly once. A partial reorder would leave the suggested order
// ambiguous, and the deferred unique constraint would reject it anyway with a
// message no Agent can act on.
func ValidateOrdinalSet(existing []string, submitted []string) *Rejection {
	want := make(map[string]bool, len(existing))
	for _, id := range existing {
		want[id] = true
	}
	seen := make(map[string]bool, len(submitted))
	for _, id := range submitted {
		if !want[id] {
			return reject(RuleMilestoneOrdinalSet,
				fmt.Sprintf("Milestone %s is not part of this Roadmap. `milestone_ids` must list exactly the Milestones of the Roadmap, once each, in the new order.", id),
				map[string]any{"unknown_milestone_id": id})
		}
		if seen[id] {
			return reject(RuleMilestoneOrdinalSet,
				fmt.Sprintf("Milestone %s appears twice. `milestone_ids` must list exactly the Milestones of the Roadmap, once each, in the new order.", id),
				map[string]any{"duplicate_milestone_id": id})
		}
		seen[id] = true
	}
	if len(submitted) != len(existing) {
		missing := make([]string, 0, len(existing)-len(submitted))
		for _, id := range existing {
			if !seen[id] {
				missing = append(missing, id)
			}
		}
		return reject(RuleMilestoneOrdinalSet,
			fmt.Sprintf("`milestone_ids` lists %d of the Roadmap's %d Milestones. List them all, once each, in the new order. Missing: %s.",
				len(submitted), len(existing), strings.Join(missing, ", ")),
			map[string]any{"submitted": len(submitted), "expected": len(existing), "missing": missing})
	}
	return nil
}
