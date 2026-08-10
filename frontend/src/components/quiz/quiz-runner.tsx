"use client";

import Link from "next/link";
import { useCallback, useMemo, useRef, useState } from "react";

import { isApiError, readableError } from "@/lib/api/errors";
import { useQuiz, useSubmitAttempt } from "@/lib/api/hooks";
import type { AnswerInput, MarkedAttempt, QuizQuestion } from "@/lib/api/types";
import { cx, percent, plural } from "@/lib/format";
import { routes } from "@/lib/routes";
import { AttemptHistory } from "./attempt-history";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorState,
  LinkButton,
  LoadingRegion,
  Skeleton,
  Spinner,
} from "@/components/ui";

type Given = { choice_id?: string; text?: string };

export function QuizRunner({ roadmapId, milestoneId }: { roadmapId: string; milestoneId: string }) {
  const quiz = useQuiz(roadmapId, milestoneId);
  const submit = useSubmitAttempt(roadmapId, milestoneId);

  const [given, setGiven] = useState<Record<string, Given>>({});
  const [result, setResult] = useState<MarkedAttempt | null>(null);

  const resultHeading = useRef<HTMLHeadingElement | null>(null);
  const formTop = useRef<HTMLDivElement | null>(null);

  const questions = useMemo(
    () => [...(quiz.data?.questions ?? [])].sort((a, b) => a.ordinal - b.ordinal),
    [quiz.data],
  );

  const answeredCount = questions.filter((question) => {
    const value = given[question.id];
    if (!value) return false;
    return question.question_type === "multiple_choice"
      ? Boolean(value.choice_id)
      : Boolean(value.text?.trim());
  }).length;

  const retake = useCallback(() => {
    setResult(null);
    setGiven({});
    submit.reset();
    requestAnimationFrame(() => formTop.current?.focus());
  }, [submit]);

  function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();

    const answers: AnswerInput[] = [];
    for (const question of questions) {
      const value = given[question.id];
      if (!value) continue;
      if (question.question_type === "multiple_choice") {
        if (value.choice_id) answers.push({ question_id: question.id, choice_id: value.choice_id });
      } else if (value.text?.trim()) {
        answers.push({ question_id: question.id, text: value.text });
      }
    }

    submit.mutate(
      { answers },
      {
        onSuccess: (attempt) => {
          setResult(attempt);
          requestAnimationFrame(() => resultHeading.current?.focus());
        },
      },
    );
  }

  /* ------------------------------------------------------------ states */

  if (quiz.isLoading) {
    return (
      <LoadingRegion label="Loading the Quiz">
        <Skeleton className="h-4 w-40" />
        <Skeleton className="mt-4 h-8 w-2/3" />
        <div className="mt-8 space-y-4">
          {[0, 1, 2].map((index) => (
            <Card key={index} className="p-5">
              <Skeleton className="h-4 w-3/4" />
              <Skeleton className="mt-4 h-9 w-full" />
              <Skeleton className="mt-2 h-9 w-full" />
            </Card>
          ))}
        </div>
      </LoadingRegion>
    );
  }

  if (quiz.isError) {
    if (isApiError(quiz.error) && quiz.error.isNotFound) {
      return (
        <EmptyState
          title="There is no Quiz here"
          action={
            <LinkButton href={routes.milestone(roadmapId, milestoneId)} variant="primary">
              Back to the Milestone
            </LinkButton>
          }
        >
          A Milestone owns at most one Quiz, and this one has none. Your Agent can attach one.
        </EmptyState>
      );
    }
    return (
      <ErrorState
        title="Could not load the Quiz"
        message={readableError(quiz.error)}
        onRetry={() => void quiz.refetch()}
        retrying={quiz.isFetching}
      />
    );
  }

  if (!quiz.data) return null;

  const unanswered = questions.length - answeredCount;

  return (
    <div>
      <nav aria-label="Breadcrumb" className="mb-6">
        <Link
          href={routes.milestone(roadmapId, milestoneId)}
          className="text-sm text-muted-foreground transition-colors hover:text-foreground"
        >
          ← {quiz.data.milestone_title}
        </Link>
      </nav>

      <header className="mb-8">
        <p className="text-xs font-medium tracking-wide text-muted-foreground uppercase">Quiz</p>
        <h1 className="mt-2 text-2xl font-semibold tracking-tight text-balance sm:text-3xl">
          {quiz.data.milestone_title}
        </h1>
        <p className="mt-2 text-sm text-muted-foreground">
          {questions.length} {plural(questions.length, "question")}. Marked as soon as you submit,
          and you can retake it as many times as you want — every Attempt is kept.
        </p>
      </header>

      {result ? (
        <Results
          result={result}
          questions={questions}
          headingRef={resultHeading}
          onRetake={retake}
          roadmapId={roadmapId}
          milestoneId={milestoneId}
        />
      ) : (
        <form onSubmit={onSubmit} noValidate>
          <div ref={formTop} tabIndex={-1} className="outline-none" />

          <ol className="space-y-4">
            {questions.map((question, index) => (
              <QuestionCard
                key={question.id}
                question={question}
                index={index}
                value={given[question.id]}
                onChange={(next) => setGiven((previous) => ({ ...previous, [question.id]: next }))}
                disabled={submit.isPending}
              />
            ))}
          </ol>

          {submit.isError ? (
            <div role="alert" className="mt-6">
              <ErrorState
                title="Your Attempt was not submitted"
                message={readableError(submit.error)}
              />
            </div>
          ) : null}

          <div className="mt-8 flex flex-wrap items-center gap-4 border-t border-border pt-6">
            <Button type="submit" variant="primary" disabled={submit.isPending}>
              {submit.isPending ? <Spinner /> : null}
              Submit and mark
            </Button>
            <p aria-live="polite" className="text-sm text-muted-foreground">
              {unanswered === 0
                ? "All questions answered."
                : `${unanswered} unanswered — ${unanswered === 1 ? "it" : "they"} will be marked wrong.`}
            </p>
          </div>
        </form>
      )}

      <AttemptHistory
        roadmapId={roadmapId}
        milestoneId={milestoneId}
        highlightAttemptId={result?.attempt_id}
      />
    </div>
  );
}

/* --------------------------------------------------------------- question */

function QuestionCard({
  question,
  index,
  value,
  onChange,
  disabled,
}: {
  question: QuizQuestion;
  index: number;
  value: Given | undefined;
  onChange: (next: Given) => void;
  disabled: boolean;
}) {
  const promptId = `question-${question.id}-prompt`;

  return (
    <Card as="li" className="p-5 sm:p-6">
      {question.question_type === "multiple_choice" ? (
        <fieldset disabled={disabled}>
          <legend id={promptId} className="text-base font-medium text-pretty">
            <span className="mr-2 text-muted-foreground">{index + 1}.</span>
            {question.prompt}
          </legend>

          <div className="mt-4 space-y-2">
            {[...(question.choices ?? [])]
              .sort((a, b) => a.ordinal - b.ordinal)
              .map((choice) => {
                const id = `choice-${choice.id}`;
                const selected = value?.choice_id === choice.id;
                return (
                  <div key={choice.id}>
                    <input
                      type="radio"
                      id={id}
                      name={`question-${question.id}`}
                      value={choice.id}
                      checked={selected}
                      onChange={() => onChange({ choice_id: choice.id })}
                      className="peer sr-only"
                    />
                    <label
                      htmlFor={id}
                      className={cx(
                        "flex cursor-pointer items-start gap-3 rounded-lg border px-4 py-3 text-sm transition-colors",
                        "peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring",
                        selected
                          ? "border-accent bg-accent/10"
                          : "border-input bg-card hover:border-accent/40 hover:bg-muted",
                      )}
                    >
                      <span
                        aria-hidden="true"
                        className={cx(
                          "mt-0.5 grid size-4 shrink-0 place-items-center rounded-full border-2",
                          selected ? "border-accent" : "border-input",
                        )}
                      >
                        {selected ? <span className="size-2 rounded-full bg-accent" /> : null}
                      </span>
                      <span className="min-w-0 flex-1">{choice.body}</span>
                    </label>
                  </div>
                );
              })}
          </div>
        </fieldset>
      ) : (
        <div>
          <label htmlFor={`short-${question.id}`} className="block text-base font-medium text-pretty">
            <span className="mr-2 text-muted-foreground">{index + 1}.</span>
            {question.prompt}
          </label>
          <input
            id={`short-${question.id}`}
            type="text"
            autoComplete="off"
            disabled={disabled}
            value={value?.text ?? ""}
            onChange={(event) => onChange({ text: event.target.value })}
            aria-describedby={`short-${question.id}-hint`}
            className="mt-4 w-full rounded-lg border border-input bg-background px-3.5 py-2.5 text-sm disabled:opacity-60"
            placeholder="Type your answer"
          />
          <p id={`short-${question.id}-hint`} className="mt-1.5 text-xs text-muted-foreground">
            Capitalisation and surrounding spaces are ignored.
          </p>
        </div>
      )}
    </Card>
  );
}

/* ---------------------------------------------------------------- results */

function Results({
  result,
  questions,
  headingRef,
  onRetake,
  roadmapId,
  milestoneId,
}: {
  result: MarkedAttempt;
  questions: QuizQuestion[];
  headingRef: React.RefObject<HTMLHeadingElement | null>;
  onRetake: () => void;
  roadmapId: string;
  milestoneId: string;
}) {
  const pct = percent(result.correct_count, result.question_count);
  const wrong = result.answers.filter((answer) => !answer.is_correct);
  const promptFor = new Map(questions.map((question) => [question.id, question.prompt]));

  return (
    <section aria-labelledby="result-heading">
      <Card
        className={cx(
          "p-6",
          wrong.length === 0 ? "border-success/40 bg-success-soft" : "border-border",
        )}
      >
        <h2
          id="result-heading"
          ref={headingRef}
          tabIndex={-1}
          className="text-xl font-semibold tracking-tight outline-none"
        >
          {result.correct_count} out of {result.question_count} correct
          <span className="ml-2 text-base font-normal text-muted-foreground">({pct}%)</span>
        </h2>
        <p className="mt-1.5 text-sm text-muted-foreground">
          {wrong.length === 0
            ? "Everything right. This Attempt is saved and your Agent can see it."
            : `${wrong.length} to look at again — ${wrong.length === 1 ? "it is" : "they are"} explained below.`}
        </p>

        <div className="mt-5 flex flex-wrap gap-3">
          <Button variant="primary" onClick={onRetake}>
            Retake the Quiz
          </Button>
          <LinkButton href={routes.milestone(roadmapId, milestoneId)}>
            Back to the Milestone
          </LinkButton>
          <LinkButton href={routes.roadmap(roadmapId)} variant="ghost">
            Back to the Roadmap
          </LinkButton>
        </div>
      </Card>

      <ol className="mt-4 space-y-3">
        {[...result.answers]
          .sort((a, b) => a.ordinal - b.ordinal)
          .map((answer, index) => (
            <Card
              as="li"
              // Ordinal, not question_id: the id is null on an Attempt whose
              // Quiz has since been rewritten.
              key={answer.ordinal}
              className={cx("p-5", answer.is_correct ? "" : "border-danger/30")}
            >
              <div className="flex items-start justify-between gap-3">
                <p className="text-base font-medium text-pretty">
                  <span className="mr-2 text-muted-foreground">{index + 1}.</span>
                  {/* A null question_id is the rewrite itself: there is no
                      question left to look up, which the fallback already says. */}
                  {(answer.question_id ? promptFor.get(answer.question_id) : undefined) ??
                    "This question has changed since you sat it."}
                </p>
                <Badge tone={answer.is_correct ? "success" : "danger"}>
                  {answer.is_correct ? "Correct" : "Wrong"}
                </Badge>
              </div>

              <dl className="mt-4 space-y-2 text-sm">
                <div className="flex gap-2">
                  <dt className="w-28 shrink-0 text-muted-foreground">Your answer</dt>
                  <dd
                    className={cx(
                      "min-w-0 flex-1",
                      answer.is_correct ? "text-success" : "text-danger",
                    )}
                  >
                    {answer.given.trim() ? answer.given : <em>left blank</em>}
                  </dd>
                </div>
                {!answer.is_correct ? (
                  <div className="flex gap-2">
                    <dt className="w-28 shrink-0 text-muted-foreground">Correct answer</dt>
                    <dd className="min-w-0 flex-1 font-medium">{answer.correct_answer}</dd>
                  </div>
                ) : null}
              </dl>

              {answer.explanation ? (
                <p className="mt-4 rounded-lg bg-muted px-3.5 py-3 text-sm leading-relaxed text-muted-foreground">
                  {answer.explanation}
                </p>
              ) : null}
            </Card>
          ))}
      </ol>
    </section>
  );
}
