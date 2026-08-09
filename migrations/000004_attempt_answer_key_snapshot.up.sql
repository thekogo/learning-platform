-- `GET /api/roadmaps/{id}/milestones/{mid}/attempts/{aid}` returns a past
-- Attempt in the same shape as a freshly marked one, which includes
-- `correct_answer` and `explanation`. Neither can be looked up at read time:
-- quiz_attempt_answers.question_id goes null when the Agent rewrites the Quiz,
-- and rewriting after a low mark is the expected case, not the rare one.
--
-- So the key is snapshotted alongside the prompt and the answer, for the same
-- reason those are: an Attempt has to still read correctly forever.
--
-- Existing rows get empty strings. They predate the endpoint and there is no
-- honest value to backfill.

begin;

alter table quiz_attempt_answers
  add column correct_answer text not null default '',
  add column explanation    text not null default '';

commit;
