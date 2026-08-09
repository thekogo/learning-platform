package service_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/thekogo/learning-platform/backend/internal/domain"
	"github.com/thekogo/learning-platform/backend/internal/service"
)

func storedQuiz() domain.Quiz {
	return domain.Quiz{
		ID: "quiz-1", MilestoneID: "milestone-1",
		Questions: []domain.Question{
			{
				ID: "q1", Ordinal: 1, QuestionType: domain.QuestionMultipleChoice,
				Prompt:      "Which value is moved?",
				Explanation: "Assignment moves a non-Copy value.",
				Choices: []domain.Choice{
					{ID: "c1", Ordinal: 1, Body: "String", IsCorrect: true},
					{ID: "c2", Ordinal: 2, Body: "i32"},
					{ID: "c3", Ordinal: 3, Body: "&str"},
				},
			},
			{
				ID: "q2", Ordinal: 2, QuestionType: domain.QuestionShortAnswer,
				Prompt:          "Name the rule.",
				AcceptedAnswers: []string{"Ownership", "the ownership rule"},
				Explanation:     "Every value has exactly one owner.",
			},
		},
	}
}

// TestQuizViewNeverCarriesTheAnswerKey asserts on the serialised JSON rather
// than on the struct. A key can leak through a stray json tag on a field that
// looked harmless, and a struct-level assertion would not see it.
func TestQuizViewNeverCarriesTheAnswerKey(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(service.NewQuizView(storedQuiz(), "Move semantics"))
	if err != nil {
		t.Fatalf("marshalling the quiz view: %v", err)
	}
	body := string(raw)

	forbidden := []string{
		"is_correct", "isCorrect", "IsCorrect",
		"accepted_answers", "acceptedAnswers", "AcceptedAnswers",
		"explanation", "Explanation",
		// The key's *values*, in case a future field carries them under
		// another name.
		"Ownership", "the ownership rule",
		"Assignment moves a non-Copy value.",
		"Every value has exactly one owner.",
	}
	for _, needle := range forbidden {
		if strings.Contains(body, needle) {
			t.Errorf("the quiz delivered to a Learner must not contain %q; got:\n%s", needle, body)
		}
	}
}

// TestQuizViewKeepsWhatTheLearnerNeeds is the other half: stripping the key
// must not strip the question.
func TestQuizViewKeepsWhatTheLearnerNeeds(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(service.NewQuizView(storedQuiz(), "Move semantics"))
	if err != nil {
		t.Fatalf("marshalling the quiz view: %v", err)
	}

	var got struct {
		QuizID         string `json:"quiz_id"`
		MilestoneID    string `json:"milestone_id"`
		MilestoneTitle string `json:"milestone_title"`
		Questions      []struct {
			ID           string `json:"id"`
			Ordinal      int    `json:"ordinal"`
			QuestionType string `json:"question_type"`
			Prompt       string `json:"prompt"`
			Choices      []struct {
				ID      string `json:"id"`
				Ordinal int    `json:"ordinal"`
				Body    string `json:"body"`
			} `json:"choices"`
		} `json:"questions"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshalling: %v", err)
	}

	if got.QuizID != "quiz-1" || got.MilestoneID != "milestone-1" {
		t.Fatalf("quiz ids not carried through: %+v", got)
	}
	if got.MilestoneTitle != "Move semantics" {
		t.Errorf("milestone_title = %q; the Learner needs to know what they are being tested on", got.MilestoneTitle)
	}
	if len(got.Questions) != 2 {
		t.Fatalf("expected 2 questions, got %d", len(got.Questions))
	}
	if got.Questions[0].Prompt == "" || got.Questions[0].QuestionType != domain.QuestionMultipleChoice {
		t.Errorf("multiple choice question not carried through: %+v", got.Questions[0])
	}
	if len(got.Questions[0].Choices) != 3 {
		t.Fatalf("expected 3 choices, got %d", len(got.Questions[0].Choices))
	}
	for _, c := range got.Questions[0].Choices {
		if c.ID == "" || c.Body == "" {
			t.Errorf("a choice needs an id and a body to be answerable: %+v", c)
		}
	}
	if len(got.Questions[1].Choices) != 0 {
		t.Error("a short answer question has no choices")
	}
}

// TestQuizViewFieldsAreExhaustive fails if someone adds a field to the view
// types, forcing a fresh look at whether it belongs in front of a Learner.
func TestQuizViewFieldsAreExhaustive(t *testing.T) {
	t.Parallel()

	raw, _ := json.Marshal(service.NewQuizView(storedQuiz(), "Move semantics"))
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "quiz", top, "quiz_id", "milestone_id", "milestone_title", "questions")

	var questions []map[string]json.RawMessage
	if err := json.Unmarshal(top["questions"], &questions); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "question", questions[0], "id", "ordinal", "question_type", "prompt", "choices")
	assertKeys(t, "short answer question", questions[1], "id", "ordinal", "question_type", "prompt")

	var choices []map[string]json.RawMessage
	if err := json.Unmarshal(questions[0]["choices"], &choices); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "choice", choices[0], "id", "ordinal", "body")
}

func assertKeys(t *testing.T, what string, got map[string]json.RawMessage, want ...string) {
	t.Helper()
	allowed := make(map[string]bool, len(want))
	for _, k := range want {
		allowed[k] = true
	}
	for k := range got {
		if !allowed[k] {
			t.Errorf("%s carries an unexpected field %q; decide deliberately whether a Learner may see it", what, k)
		}
	}
}
