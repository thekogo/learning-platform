package domain_test

import (
	"errors"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/domain"
)

func mcQuestion() domain.Question {
	return domain.Question{
		ID: "q-mc", Ordinal: 1, QuestionType: domain.QuestionMultipleChoice,
		Prompt:      "Which value is moved?",
		Explanation: "Assignment moves a non-Copy value.",
		Choices: []domain.Choice{
			{ID: "c1", Ordinal: 1, Body: "String"},
			{ID: "c2", Ordinal: 2, Body: "i32"},
			{ID: "c3", Ordinal: 3, Body: "&str"},
		},
	}
}

func mcQuestionWithCorrect(correctID string) domain.Question {
	q := mcQuestion()
	for i := range q.Choices {
		q.Choices[i].IsCorrect = q.Choices[i].ID == correctID
	}
	return q
}

func saQuestion() domain.Question {
	return domain.Question{
		ID: "q-sa", Ordinal: 2, QuestionType: domain.QuestionShortAnswer,
		Prompt:          "Name the rule that governs a value's lifetime.",
		AcceptedAnswers: []string{"Ownership", "the ownership rule"},
		Explanation:     "Every value has exactly one owner.",
	}
}

func str(s string) *string { return &s }

func TestMarkMultipleChoice(t *testing.T) {
	t.Parallel()

	questions := []domain.Question{mcQuestionWithCorrect("c1")}

	tests := []struct {
		name      string
		choiceID  *string
		wantRight bool
		wantGiven string
	}{
		{"the correct choice is marked right", str("c1"), true, "String"},
		{"a wrong choice is marked wrong", str("c2"), false, "i32"},
		{"a skipped question is marked wrong with nothing given", nil, false, ""},
		{"an empty choice id counts as skipped", str(""), false, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			marking, err := domain.Mark(questions, []domain.SubmittedAnswer{{QuestionID: "q-mc", ChoiceID: tc.choiceID}})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(marking.Answers) != 1 {
				t.Fatalf("expected one marked answer, got %d", len(marking.Answers))
			}
			got := marking.Answers[0]
			if got.IsCorrect != tc.wantRight {
				t.Errorf("is_correct = %v, want %v", got.IsCorrect, tc.wantRight)
			}
			if got.Given != tc.wantGiven {
				t.Errorf("given = %q, want %q", got.Given, tc.wantGiven)
			}
			if got.CorrectAnswer != "String" {
				t.Errorf("correct_answer = %q, want the body of the correct choice", got.CorrectAnswer)
			}
			if got.Explanation == "" {
				t.Error("the explanation is the feedback loop; it must be returned after marking")
			}
			wantCount := 0
			if tc.wantRight {
				wantCount = 1
			}
			if marking.CorrectCount != wantCount {
				t.Errorf("correct_count = %d, want %d", marking.CorrectCount, wantCount)
			}
			if marking.QuestionCount != 1 {
				t.Errorf("question_count = %d, want 1", marking.QuestionCount)
			}
		})
	}
}

// TestMarkShortAnswer covers the comparison rule the contract states: trimmed
// and case-insensitive against accepted_answers.
func TestMarkShortAnswer(t *testing.T) {
	t.Parallel()

	questions := []domain.Question{saQuestion()}

	tests := []struct {
		name      string
		text      *string
		wantRight bool
		wantGiven string
	}{
		{"an exact match is right", str("Ownership"), true, "Ownership"},
		{"surrounding whitespace is trimmed", str("   Ownership\t\n"), true, "Ownership"},
		{"case is ignored", str("OWNERSHIP"), true, "OWNERSHIP"},
		{"case and whitespace together", str("  ownership  "), true, "ownership"},
		{"a second accepted spelling is right", str("The Ownership Rule"), true, "The Ownership Rule"},
		{"a non-matching answer is wrong", str("borrowing"), false, "borrowing"},
		{"an internal difference is not forgiven", str("owner ship"), false, "owner ship"},
		{"an empty answer is wrong", str("   "), false, ""},
		{"a skipped question is wrong", nil, false, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			marking, err := domain.Mark(questions, []domain.SubmittedAnswer{{QuestionID: "q-sa", Text: tc.text}})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := marking.Answers[0]
			if got.IsCorrect != tc.wantRight {
				t.Errorf("is_correct = %v, want %v", got.IsCorrect, tc.wantRight)
			}
			if got.Given != tc.wantGiven {
				t.Errorf("given = %q, want %q (stored trimmed, as submitted otherwise)", got.Given, tc.wantGiven)
			}
			if got.CorrectAnswer != "Ownership" {
				t.Errorf("correct_answer = %q, want the first accepted answer", got.CorrectAnswer)
			}
		})
	}
}

func TestMarkAcceptedAnswersAreThemselvesTrimmed(t *testing.T) {
	t.Parallel()

	q := saQuestion()
	q.AcceptedAnswers = []string{"  Ownership  "}
	marking, err := domain.Mark([]domain.Question{q}, []domain.SubmittedAnswer{{QuestionID: "q-sa", Text: str("ownership")}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !marking.Answers[0].IsCorrect {
		t.Error("an accepted answer stored with stray whitespace must still match")
	}
}

func TestMarkWholeQuiz(t *testing.T) {
	t.Parallel()

	questions := []domain.Question{mcQuestionWithCorrect("c1"), saQuestion()}
	marking, err := domain.Mark(questions, []domain.SubmittedAnswer{
		{QuestionID: "q-sa", Text: str("ownership")},
		{QuestionID: "q-mc", ChoiceID: str("c3")},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if marking.CorrectCount != 1 || marking.QuestionCount != 2 {
		t.Fatalf("got %d/%d, want 1/2", marking.CorrectCount, marking.QuestionCount)
	}
	// Answers come back in the Quiz's own order, whatever order they arrived in.
	if marking.Answers[0].QuestionID != "q-mc" || marking.Answers[1].QuestionID != "q-sa" {
		t.Errorf("answers should follow the Quiz's ordinal order, got %s then %s",
			marking.Answers[0].QuestionID, marking.Answers[1].QuestionID)
	}
}

func TestMarkUnansweredQuestionsStillAppear(t *testing.T) {
	t.Parallel()

	questions := []domain.Question{mcQuestionWithCorrect("c1"), saQuestion()}
	marking, err := domain.Mark(questions, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(marking.Answers) != 2 {
		t.Fatalf("every question must be marked, got %d of 2", len(marking.Answers))
	}
	if marking.CorrectCount != 0 {
		t.Errorf("skipping is not a way to avoid a wrong mark, got %d correct", marking.CorrectCount)
	}
}

func TestMarkRejectsUnmarkableSubmissions(t *testing.T) {
	t.Parallel()

	questions := []domain.Question{mcQuestionWithCorrect("c1")}

	tests := []struct {
		name      string
		submitted []domain.SubmittedAnswer
	}{
		{"an answer for a question outside the quiz", []domain.SubmittedAnswer{{QuestionID: "q-other", ChoiceID: str("c1")}}},
		{"a choice belonging to another question", []domain.SubmittedAnswer{{QuestionID: "q-mc", ChoiceID: str("c9")}}},
		{"the same question answered twice", []domain.SubmittedAnswer{
			{QuestionID: "q-mc", ChoiceID: str("c1")},
			{QuestionID: "q-mc", ChoiceID: str("c2")},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := domain.Mark(questions, tc.submitted)
			var unanswerable *domain.ErrUnanswerable
			if !errors.As(err, &unanswerable) {
				t.Fatalf("expected an ErrUnanswerable, got %v", err)
			}
		})
	}
}
