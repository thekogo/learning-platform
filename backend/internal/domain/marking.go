package domain

import (
	"fmt"
	"strings"
)

// A SubmittedAnswer is one answer as the Learner's browser sends it. Exactly
// one of ChoiceID and Text is meaningful, chosen by the question's type.
type SubmittedAnswer struct {
	QuestionID string  `json:"question_id"`
	ChoiceID   *string `json:"choice_id,omitempty"`
	Text       *string `json:"text,omitempty"`
}

// A MarkedAnswer is one marked answer. It carries the key, so it is only ever
// produced in response to a submission — never by the GET quiz endpoint.
type MarkedAnswer struct {
	QuestionID    string
	Ordinal       int
	Prompt        string
	IsCorrect     bool
	Given         string
	CorrectAnswer string
	Explanation   string
}

// A Marking is the result of marking one Attempt.
type Marking struct {
	Answers       []MarkedAnswer
	CorrectCount  int
	QuestionCount int
}

// ErrUnanswerable reports a submission the platform cannot mark: an answer for
// a question that is not in this Quiz, or a choice that is not one of the
// question's own choices. It is a client error, not a Learner mistake.
type ErrUnanswerable struct{ Reason string }

func (e *ErrUnanswerable) Error() string { return e.Reason }

// Mark grades a submission against the Quiz's answer keys.
//
// Every question in the Quiz appears in the result, in ordinal order.
// A question the Learner skipped is marked incorrect with an empty `Given` —
// skipping is not a way to avoid a wrong mark.
//
// Short answers are compared after trimming surrounding whitespace and
// ignoring case, per the contract.
func Mark(questions []Question, submitted []SubmittedAnswer) (Marking, error) {
	byQuestion := make(map[string]SubmittedAnswer, len(submitted))
	known := make(map[string]Question, len(questions))
	for _, q := range questions {
		known[q.ID] = q
	}
	for _, a := range submitted {
		if _, ok := known[a.QuestionID]; !ok {
			return Marking{}, &ErrUnanswerable{Reason: fmt.Sprintf("answer given for question %s, which is not part of this Quiz", a.QuestionID)}
		}
		if _, dup := byQuestion[a.QuestionID]; dup {
			return Marking{}, &ErrUnanswerable{Reason: fmt.Sprintf("question %s was answered twice", a.QuestionID)}
		}
		byQuestion[a.QuestionID] = a
	}

	out := Marking{
		Answers:       make([]MarkedAnswer, 0, len(questions)),
		QuestionCount: len(questions),
	}
	for _, q := range questions {
		marked, err := markOne(q, byQuestion[q.ID])
		if err != nil {
			return Marking{}, err
		}
		if marked.IsCorrect {
			out.CorrectCount++
		}
		out.Answers = append(out.Answers, marked)
	}
	return out, nil
}

func markOne(q Question, a SubmittedAnswer) (MarkedAnswer, error) {
	m := MarkedAnswer{
		QuestionID:  q.ID,
		Ordinal:     q.Ordinal,
		Prompt:      q.Prompt,
		Explanation: q.Explanation,
	}

	switch q.QuestionType {
	case QuestionMultipleChoice:
		for _, c := range q.Choices {
			if c.IsCorrect {
				m.CorrectAnswer = c.Body
				break
			}
		}
		if a.ChoiceID == nil || *a.ChoiceID == "" {
			return m, nil // skipped
		}
		for _, c := range q.Choices {
			if c.ID == *a.ChoiceID {
				m.Given = c.Body
				m.IsCorrect = c.IsCorrect
				return m, nil
			}
		}
		return MarkedAnswer{}, &ErrUnanswerable{
			Reason: fmt.Sprintf("choice %s is not one of the choices for question %s", *a.ChoiceID, q.ID),
		}

	case QuestionShortAnswer:
		if len(q.AcceptedAnswers) > 0 {
			m.CorrectAnswer = q.AcceptedAnswers[0]
		}
		if a.Text == nil {
			return m, nil // skipped
		}
		given := strings.TrimSpace(*a.Text)
		m.Given = given
		if given == "" {
			return m, nil
		}
		for _, accepted := range q.AcceptedAnswers {
			if strings.EqualFold(given, strings.TrimSpace(accepted)) {
				m.IsCorrect = true
				break
			}
		}
		return m, nil
	}

	return MarkedAnswer{}, &ErrUnanswerable{
		Reason: fmt.Sprintf("question %s has unsupported type %q", q.ID, q.QuestionType),
	}
}
