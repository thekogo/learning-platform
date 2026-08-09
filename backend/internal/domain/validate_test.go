package domain_test

import (
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

// ---------------------------------------------------------------- builders

func reference() domain.ReferenceInput {
	return domain.ReferenceInput{URL: "https://doc.rust-lang.org/book/ch04-01-what-is-ownership.html", Title: "The Book"}
}

func milestone(refs ...domain.ReferenceInput) domain.MilestoneInput {
	if refs == nil {
		refs = []domain.ReferenceInput{reference()}
	}
	return domain.MilestoneInput{Title: "Ownership", Body: "Move semantics.", References: refs}
}

func milestones(n int) []domain.MilestoneInput {
	out := make([]domain.MilestoneInput, 0, n)
	for i := 0; i < n; i++ {
		m := milestone()
		m.Title = "Milestone"
		out = append(out, m)
	}
	return out
}

func roadmap(ms []domain.MilestoneInput) domain.RoadmapInput {
	return domain.RoadmapInput{Title: "Rust ownership", Goal: "Explain borrowing", Milestones: ms}
}

func multipleChoice(correct int, choices int) domain.QuestionInput {
	q := domain.QuestionInput{QuestionType: domain.QuestionMultipleChoice, Prompt: "What moves?"}
	for i := 0; i < choices; i++ {
		q.Choices = append(q.Choices, domain.ChoiceInput{Body: "option", IsCorrect: i < correct})
	}
	return q
}

func shortAnswer(accepted ...string) domain.QuestionInput {
	return domain.QuestionInput{
		QuestionType:    domain.QuestionShortAnswer,
		Prompt:          "Name the rule.",
		AcceptedAnswers: accepted,
	}
}

func quiz(questions ...domain.QuestionInput) *domain.QuizInput {
	return &domain.QuizInput{Questions: questions}
}

func goodQuestions(n int) []domain.QuestionInput {
	out := make([]domain.QuestionInput, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, multipleChoice(1, 3))
	}
	return out
}

// ---------------------------------------------------------------- the table

// TestValidateRoadmapBounds walks every rule in the contract's validation
// table at both sides of its boundary. A rule that is only tested on the
// failing side is a rule that could be off by one and still look correct.
func TestValidateRoadmapBounds(t *testing.T) {
	t.Parallel()

	bigBody := strings.Repeat("x", domain.MaxMilestoneBodyBytes)
	overBody := strings.Repeat("x", domain.MaxMilestoneBodyBytes+1)

	withBody := func(ms []domain.MilestoneInput, body string) []domain.MilestoneInput {
		ms[0].Body = body
		return ms
	}
	withQuiz := func(ms []domain.MilestoneInput, q *domain.QuizInput) []domain.MilestoneInput {
		ms[0].Quiz = q
		return ms
	}

	tests := []struct {
		name     string
		in       domain.RoadmapInput
		wantRule string // empty means the submission must be accepted
	}{
		{"two milestones is one too few", roadmap(milestones(2)), domain.RuleMilestoneCount},
		{"three milestones is the floor", roadmap(milestones(3)), ""},
		{"thirty milestones is the ceiling", roadmap(milestones(30)), ""},
		{"thirty-one milestones is one too many", roadmap(milestones(31)), domain.RuleMilestoneCount},

		{"a milestone with no reference is refused", func() domain.RoadmapInput {
			ms := milestones(3)
			ms[1].References = nil
			return roadmap(ms)
		}(), domain.RuleMilestoneReferenceRequired},
		{"a milestone with one reference is enough", roadmap(milestones(3)), ""},
		{"an empty reference list is refused", func() domain.RoadmapInput {
			ms := milestones(3)
			ms[0].References = []domain.ReferenceInput{}
			return roadmap(ms)
		}(), domain.RuleMilestoneReferenceRequired},
		{"a relative reference url is refused", func() domain.RoadmapInput {
			ms := milestones(3)
			ms[0].References = []domain.ReferenceInput{{URL: "/notes/ownership"}}
			return roadmap(ms)
		}(), domain.RuleReferenceURL},

		{"a body of exactly 20 KB is allowed", roadmap(withBody(milestones(3), bigBody)), ""},
		{"a body of 20 KB plus one byte is refused", roadmap(withBody(milestones(3), overBody)), domain.RuleMilestoneBodySize},

		{"a quiz with two questions is refused", roadmap(withQuiz(milestones(3), quiz(goodQuestions(2)...))), domain.RuleQuizQuestionCount},
		{"a quiz with three questions is allowed", roadmap(withQuiz(milestones(3), quiz(goodQuestions(3)...))), ""},

		{"two choices is one too few", roadmap(withQuiz(milestones(3), quiz(multipleChoice(1, 2), multipleChoice(1, 3), multipleChoice(1, 3)))), domain.RuleChoiceCount},
		{"three choices is the floor", roadmap(withQuiz(milestones(3), quiz(goodQuestions(3)...))), ""},
		{"two correct choices is refused", roadmap(withQuiz(milestones(3), quiz(multipleChoice(2, 4), multipleChoice(1, 3), multipleChoice(1, 3)))), domain.RuleCorrectChoiceCount},
		{"no correct choice is refused", roadmap(withQuiz(milestones(3), quiz(multipleChoice(0, 3), multipleChoice(1, 3), multipleChoice(1, 3)))), domain.RuleCorrectChoiceCount},

		{"a short answer with no accepted answers is refused",
			roadmap(withQuiz(milestones(3), quiz(shortAnswer(), multipleChoice(1, 3), multipleChoice(1, 3)))), domain.RuleAcceptedAnswerCount},
		{"a short answer with only blank accepted answers is refused",
			roadmap(withQuiz(milestones(3), quiz(shortAnswer("  "), multipleChoice(1, 3), multipleChoice(1, 3)))), domain.RuleAcceptedAnswerCount},
		{"a short answer with one accepted answer is allowed",
			roadmap(withQuiz(milestones(3), quiz(shortAnswer("ownership"), multipleChoice(1, 3), multipleChoice(1, 3)))), ""},

		{"a roadmap needs a title", func() domain.RoadmapInput {
			r := roadmap(milestones(3))
			r.Title = "  "
			return r
		}(), domain.RuleRoadmapTitleRequired},
		{"a milestone needs a title", func() domain.RoadmapInput {
			ms := milestones(3)
			ms[2].Title = ""
			return roadmap(ms)
		}(), domain.RuleMilestoneTitleRequired},
		{"an unknown question type is refused", func() domain.RoadmapInput {
			q := quiz(goodQuestions(3)...)
			q.Questions[0].QuestionType = "essay"
			return roadmap(withQuiz(milestones(3), q))
		}(), domain.RuleQuestionType},
		{"a multiple choice question may not carry accepted answers", func() domain.RoadmapInput {
			q := quiz(goodQuestions(3)...)
			q.Questions[0].AcceptedAnswers = []string{"ownership"}
			return roadmap(withQuiz(milestones(3), q))
		}(), domain.RuleQuestionType},
		{"a short answer question may not carry choices", func() domain.RoadmapInput {
			sa := shortAnswer("ownership")
			sa.Choices = []domain.ChoiceInput{{Body: "a"}}
			return roadmap(withQuiz(milestones(3), quiz(sa, multipleChoice(1, 3), multipleChoice(1, 3))))
		}(), domain.RuleQuestionType},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := domain.ValidateRoadmap(tc.in)
			switch {
			case tc.wantRule == "" && got != nil:
				t.Fatalf("expected the submission to be accepted, got rule %q: %s", got.Rule, got.Message)
			case tc.wantRule != "" && got == nil:
				t.Fatalf("expected rejection with rule %q, got none", tc.wantRule)
			case tc.wantRule != "" && got.Rule != tc.wantRule:
				t.Fatalf("expected rule %q, got %q: %s", tc.wantRule, got.Rule, got.Message)
			}
			if got != nil && strings.TrimSpace(got.Message) == "" {
				t.Fatal("a rejection with no message is useless to an Agent")
			}
		})
	}
}

// TestRejectionMessagesAreActionable guards the property the rejection log
// exists to protect: an Agent must be able to read the message and know what
// to change.
func TestRejectionMessagesAreActionable(t *testing.T) {
	t.Parallel()

	ms := milestones(3)
	ms[1].Title = "Borrowing"
	ms[1].References = nil
	got := domain.ValidateRoadmap(roadmap(ms))
	if got == nil {
		t.Fatal("expected a rejection")
	}
	for _, want := range []string{"Borrowing", "Reference"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message should name %q so the Agent can locate the problem, got: %s", want, got.Message)
		}
	}
	if got.Detail["count"] != 0 {
		t.Errorf("detail should record the offending count for the rejection log, got %#v", got.Detail)
	}
}

// TestMilestoneCountBoundsDifferByPhase pins the split the contract now draws:
// a Roadmap must be born with 3, but may be pruned to 1. The pair of rows for
// count 1 and 2 is the whole point — the old single bound made a Roadmap
// created at the minimum impossible to prune.
func TestMilestoneCountBoundsDifferByPhase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		count          int
		rejectCreating bool
		rejectEditing  bool
	}{
		{0, true, true},   // no Milestones at all is never a Roadmap
		{1, true, false},  // too thin to create, fine to prune down to
		{2, true, false},  // likewise
		{3, false, false}, // the creation floor
		{29, false, false},
		{30, false, false}, // the ceiling, which never moves
		{31, true, true},
	}

	for _, tc := range tests {
		creating := domain.ValidateMilestoneCountAtCreation(tc.count)
		if tc.rejectCreating != (creating != nil) {
			t.Errorf("creating with %d Milestones: reject=%v, got %v", tc.count, tc.rejectCreating, creating)
		}
		editing := domain.ValidateMilestoneCountWhileEditing(tc.count)
		if tc.rejectEditing != (editing != nil) {
			t.Errorf("editing to %d Milestones: reject=%v, got %v", tc.count, tc.rejectEditing, editing)
		}
		for _, got := range []*domain.Rejection{creating, editing} {
			if got != nil && got.Rule != domain.RuleMilestoneCount {
				t.Errorf("count %d rejected under rule %q", tc.count, got.Rule)
			}
		}
	}
}

// TestMilestoneCountRejectionsRecordWhichBoundWasApplied keeps the rejection
// log able to answer the question it exists for: which number was set wrong.
func TestMilestoneCountRejectionsRecordWhichBoundWasApplied(t *testing.T) {
	t.Parallel()

	creating := domain.ValidateMilestoneCountAtCreation(2)
	if creating == nil {
		t.Fatal("2 Milestones should not be creatable")
	}
	if creating.Detail["phase"] != "creation" || creating.Detail["min"] != domain.MinMilestonesAtCreation {
		t.Errorf("creation rejection detail = %#v", creating.Detail)
	}

	editing := domain.ValidateMilestoneCountWhileEditing(0)
	if editing == nil {
		t.Fatal("emptying a Roadmap should be refused")
	}
	if editing.Detail["phase"] != "editing" || editing.Detail["min"] != domain.MinMilestonesWhileEditing {
		t.Errorf("editing rejection detail = %#v", editing.Detail)
	}
}

func TestValidateConfidence(t *testing.T) {
	t.Parallel()

	five, zero, six := 5, 0, 6
	if domain.ValidateConfidence(nil) != nil {
		t.Error("an unrated Milestone is not an error: Confidence is optional")
	}
	if domain.ValidateConfidence(&five) != nil {
		t.Error("5 is a valid Confidence")
	}
	for _, bad := range []*int{&zero, &six} {
		if domain.ValidateConfidence(bad) == nil {
			t.Errorf("Confidence %d should be refused", *bad)
		}
	}
}

func TestValidateOrdinalSet(t *testing.T) {
	t.Parallel()

	existing := []string{"a", "b", "c"}
	tests := []struct {
		name      string
		submitted []string
		reject    bool
	}{
		{"a full permutation is accepted", []string{"c", "a", "b"}, false},
		{"a partial list is refused", []string{"a", "b"}, true},
		{"a duplicate is refused", []string{"a", "a", "b"}, true},
		{"a stranger is refused", []string{"a", "b", "z"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.ValidateOrdinalSet(existing, tc.submitted)
			if tc.reject != (got != nil) {
				t.Fatalf("reject=%v, got %v", tc.reject, got)
			}
		})
	}
}
