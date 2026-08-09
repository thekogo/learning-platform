-- Phase 1 schema: one Learner, one Agent, private Roadmaps only.
--
-- Conventions, per ADR-0004 (no Supabase-specific features):
--   * plain SQL, no extensions beyond what core Postgres 13+ ships
--   * text + CHECK instead of native enums, which are painful to alter
--   * no RLS; authorization lives in the Go backend
--
-- Terms are as defined in CONTEXT.md.

begin;

create or replace function set_updated_at() returns trigger language plpgsql as $$
begin
  new.updated_at = now();
  return new;
end;
$$;

-- ---------------------------------------------------------------- people

-- Deliberately not a foreign key to Supabase's auth.users: the token subject is
-- copied in, so replacing the authorization server touches this column and
-- nothing else.
create table learners (
  id            uuid primary key default gen_random_uuid(),
  auth_subject  text        not null unique,
  email         text,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);

create trigger learners_set_updated_at before update on learners
  for each row execute function set_updated_at();

-- ---------------------------------------------------------------- material

create table roadmaps (
  id          uuid primary key default gen_random_uuid(),
  owner_id    uuid        not null references learners (id) on delete cascade,
  title       text        not null,
  goal        text        not null default '',
  -- Reserved for Phase 1.5. Nothing reads it yet; a self-reference is cheap now
  -- and awkward to add once Roadmaps have children.
  forked_from uuid        references roadmaps (id) on delete set null,
  -- Owners hide Roadmaps, never erase them: Enrollments outlive deletion (Q20).
  deleted_at  timestamptz,
  created_at  timestamptz not null default now(),
  updated_at  timestamptz not null default now()
);

create index roadmaps_owner_idx on roadmaps (owner_id) where deleted_at is null;
-- Backs the content-based duplicate guard for retried Agent writes (Q25).
create index roadmaps_owner_title_idx on roadmaps (owner_id, lower(title));

create trigger roadmaps_set_updated_at before update on roadmaps
  for each row execute function set_updated_at();

create table milestones (
  id         uuid primary key default gen_random_uuid(),
  roadmap_id uuid        not null references roadmaps (id) on delete cascade,
  -- Suggested order only; nothing is gated on it (Q23).
  ordinal    int         not null,
  title      text        not null,
  body       text        not null default '',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

-- Deferred so an Agent can reorder a whole Roadmap in one transaction without
-- shuffling through gaps. Note: a deferrable constraint cannot back ON CONFLICT,
-- so upserts must target the primary key.
alter table milestones
  add constraint milestones_roadmap_ordinal_key unique (roadmap_id, ordinal)
  deferrable initially deferred;

create trigger milestones_set_updated_at before update on milestones
  for each row execute function set_updated_at();

-- At least one per Milestone. Enforced in Go, not here: the rule is about what
-- an Agent may submit, and it has to fail with an error the Agent can act on.
create table milestone_references (
  id           uuid primary key default gen_random_uuid(),
  milestone_id uuid        not null references milestones (id) on delete cascade,
  ordinal      int         not null,
  url          text        not null,
  title        text        not null default '',
  created_at   timestamptz not null default now()
);

create index milestone_references_milestone_idx
  on milestone_references (milestone_id, ordinal);

-- ---------------------------------------------------------------- quizzes

-- At most one per Milestone, hence the unique constraint on milestone_id.
create table quizzes (
  id           uuid primary key default gen_random_uuid(),
  milestone_id uuid        not null unique references milestones (id) on delete cascade,
  created_at   timestamptz not null default now(),
  updated_at   timestamptz not null default now()
);

create trigger quizzes_set_updated_at before update on quizzes
  for each row execute function set_updated_at();

create table quiz_questions (
  id               uuid primary key default gen_random_uuid(),
  quiz_id          uuid        not null references quizzes (id) on delete cascade,
  ordinal          int         not null,
  question_type    text        not null,
  prompt           text        not null,
  -- Short-answer only: the set of answers marked correct, compared
  -- case-insensitively and trimmed by the backend.
  accepted_answers text[],
  explanation      text        not null default '',
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),

  constraint quiz_questions_type_check
    check (question_type in ('multiple_choice', 'short_answer')),
  constraint quiz_questions_answer_shape_check check (
    (question_type = 'short_answer'
      and accepted_answers is not null and cardinality(accepted_answers) > 0)
    or
    (question_type = 'multiple_choice' and accepted_answers is null)
  )
);

create index quiz_questions_quiz_idx on quiz_questions (quiz_id, ordinal);

create trigger quiz_questions_set_updated_at before update on quiz_questions
  for each row execute function set_updated_at();

-- Multiple-choice only. "At least one correct, at least two distractors" is a
-- submission rule, so it lives in Go alongside the other validation (Q16).
create table quiz_choices (
  id          uuid primary key default gen_random_uuid(),
  question_id uuid        not null references quiz_questions (id) on delete cascade,
  ordinal     int         not null,
  body        text        not null,
  is_correct  boolean     not null default false,
  created_at  timestamptz not null default now()
);

create index quiz_choices_question_idx on quiz_choices (question_id, ordinal);

-- ---------------------------------------------------------------- progress

-- A Learner never has two Enrollments on the same Roadmap (Q25). Restricting
-- deletion of the Roadmap is what forces the soft delete above.
create table enrollments (
  id            uuid primary key default gen_random_uuid(),
  learner_id    uuid        not null references learners (id) on delete cascade,
  roadmap_id    uuid        not null references roadmaps (id) on delete restrict,
  started_at    timestamptz not null default now(),
  -- Set when a Learner restarts. Attempts survive a reset; progress does not.
  last_reset_at timestamptz,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),

  constraint enrollments_learner_roadmap_key unique (learner_id, roadmap_id)
);

create trigger enrollments_set_updated_at before update on enrollments
  for each row execute function set_updated_at();

create table milestone_progress (
  id            uuid primary key default gen_random_uuid(),
  enrollment_id uuid        not null references enrollments (id) on delete cascade,
  milestone_id  uuid        not null references milestones (id) on delete cascade,
  status        text        not null default 'not_started',
  -- Self-reported 1-5, never inferred. Null means not yet rated.
  confidence    smallint,
  completed_at  timestamptz,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now(),

  constraint milestone_progress_enrollment_milestone_key
    unique (enrollment_id, milestone_id),
  constraint milestone_progress_status_check
    check (status in ('not_started', 'in_progress', 'done')),
  constraint milestone_progress_confidence_check
    check (confidence is null or confidence between 1 and 5)
);

create index milestone_progress_enrollment_idx on milestone_progress (enrollment_id);

create trigger milestone_progress_set_updated_at before update on milestone_progress
  for each row execute function set_updated_at();

-- Append-only. No updated_at, and nothing in the application may UPDATE this.
-- quiz_id goes null rather than cascading, so editing a Quiz cannot erase the
-- history of Learners who already sat it.
create table quiz_attempts (
  id             uuid primary key default gen_random_uuid(),
  enrollment_id  uuid        not null references enrollments (id) on delete cascade,
  quiz_id        uuid        references quizzes (id) on delete set null,
  milestone_id   uuid        references milestones (id) on delete set null,
  correct_count  int         not null,
  question_count int         not null,
  submitted_at   timestamptz not null default now(),

  constraint quiz_attempts_counts_check
    check (question_count > 0 and correct_count between 0 and question_count)
);

create index quiz_attempts_enrollment_idx
  on quiz_attempts (enrollment_id, submitted_at desc);
create index quiz_attempts_milestone_idx
  on quiz_attempts (enrollment_id, milestone_id, submitted_at desc);

-- Also append-only. The prompt and the answer are copied in as text so an
-- Attempt still reads correctly after the Agent has rewritten the Quiz — which
-- it will, since low scores are exactly what prompt a rewrite.
create table quiz_attempt_answers (
  id              uuid primary key default gen_random_uuid(),
  attempt_id      uuid        not null references quiz_attempts (id) on delete cascade,
  question_id     uuid        references quiz_questions (id) on delete set null,
  ordinal         int         not null,
  question_prompt text        not null,
  answer_body     text        not null,
  is_correct      boolean     not null
);

create index quiz_attempt_answers_attempt_idx
  on quiz_attempt_answers (attempt_id, ordinal);

-- ---------------------------------------------------------------- agent writes

-- Replay cache for retried Agent writes (Q25). An Agent that times out retries,
-- and without this it creates a second Roadmap.
create table agent_write_requests (
  id                uuid primary key default gen_random_uuid(),
  learner_id        uuid        not null references learners (id) on delete cascade,
  client_request_id text        not null,
  tool_name         text        not null,
  response          jsonb       not null,
  created_at        timestamptz not null default now(),

  constraint agent_write_requests_learner_request_key
    unique (learner_id, client_request_id)
);

-- Rows are only useful for as long as an Agent might retry; prune on age.
create index agent_write_requests_created_idx on agent_write_requests (created_at);

-- Every rejected submission, logged from day one. This is the evidence for which
-- validation rules were set wrong (Q16) — without it, an Agent stuck in a retry
-- loop is invisible.
create table validation_rejections (
  id         uuid primary key default gen_random_uuid(),
  learner_id uuid        references learners (id) on delete set null,
  tool_name  text        not null,
  rule       text        not null,
  detail     jsonb       not null default '{}'::jsonb,
  created_at timestamptz not null default now()
);

create index validation_rejections_rule_idx on validation_rejections (rule, created_at desc);

commit;
