-- Phase 1.5: Draft/Published split, Published Versions as full snapshots,
-- Enrollments pinned to a version, and copy-on-write forking.
--
-- Terms are as defined in CONTEXT.md. See ADR-0002 for why a snapshot copy was
-- chosen over a live reference.

begin;

-- ---------------------------------------------------------------- publishing

-- A frozen snapshot of a Roadmap, released by its owner. Never changes once
-- created; editing the Draft and publishing again produces a later row here.
-- Restricted, not cascaded, on roadmap_id: a Published Version must go on
-- outliving the Roadmap it was cut from, exactly like an Enrollment.
create table published_versions (
  id          uuid primary key default gen_random_uuid(),
  roadmap_id  uuid        not null references roadmaps (id) on delete restrict,
  title       text        not null,
  goal        text        not null default '',
  published_at timestamptz not null default now()
);

-- Backs "the latest Published Version of this Roadmap", which is what a share
-- link resolves to and what a fresh Enrollment pins to.
create index published_versions_roadmap_idx
  on published_versions (roadmap_id, published_at desc);

create table published_milestones (
  id                  uuid primary key default gen_random_uuid(),
  published_version_id uuid not null references published_versions (id) on delete cascade,
  ordinal             int  not null,
  title               text not null,
  body                text not null default ''
);

create index published_milestones_version_idx
  on published_milestones (published_version_id, ordinal);

create table published_references (
  id                     uuid primary key default gen_random_uuid(),
  published_milestone_id uuid not null references published_milestones (id) on delete cascade,
  ordinal                int  not null,
  url                    text not null,
  title                  text not null default ''
);

create index published_references_milestone_idx
  on published_references (published_milestone_id, ordinal);

-- At most one per published Milestone, same as the live shape.
create table published_quizzes (
  id                     uuid primary key default gen_random_uuid(),
  published_milestone_id uuid not null unique references published_milestones (id) on delete cascade
);

create table published_quiz_questions (
  id                 uuid primary key default gen_random_uuid(),
  published_quiz_id  uuid not null references published_quizzes (id) on delete cascade,
  ordinal            int  not null,
  question_type      text not null,
  prompt             text not null,
  accepted_answers   text[],
  explanation        text not null default ''
);

create index published_quiz_questions_quiz_idx
  on published_quiz_questions (published_quiz_id, ordinal);

create table published_quiz_choices (
  id                    uuid primary key default gen_random_uuid(),
  published_question_id uuid not null references published_quiz_questions (id) on delete cascade,
  ordinal               int  not null,
  body                  text not null,
  is_correct            boolean not null default false
);

create index published_quiz_choices_question_idx
  on published_quiz_choices (published_question_id, ordinal);

-- ---------------------------------------------------------------- pinning

-- Null keeps its Phase 1 meaning: the Learner is on the live Draft, which only
-- an owner ever is. Set, it names the Published Version a non-owner's
-- Enrollment is pinned to — chosen once, at enrollment, and never moved even
-- if the owner publishes again.
alter table enrollments
  add column published_version_id uuid references published_versions (id) on delete restrict;

-- A pinned Enrollment's progress is read against the snapshot it is pinned to,
-- not the live Milestones, which the owner remains free to edit or delete out
-- from under it. Exactly one of the two Milestone columns is ever set.
alter table milestone_progress
  alter column milestone_id drop not null,
  add column published_milestone_id uuid references published_milestones (id) on delete restrict,
  drop constraint milestone_progress_enrollment_milestone_key,
  add constraint milestone_progress_milestone_shape_check
    check ((milestone_id is not null) <> (published_milestone_id is not null));

create unique index milestone_progress_enrollment_milestone_idx
  on milestone_progress (enrollment_id, milestone_id) where milestone_id is not null;
create unique index milestone_progress_enrollment_published_milestone_idx
  on milestone_progress (enrollment_id, published_milestone_id) where published_milestone_id is not null;

-- Same idea for Attempts. Unlike milestone_progress these may end up all-null
-- over time regardless of phase — quiz_id/milestone_id already go null when
-- the live row they named is deleted — so the check only forbids the shape
-- that can never be correct: both a live and a published Milestone at once.
alter table quiz_attempts
  add column published_quiz_id uuid references published_quizzes (id) on delete restrict,
  add column published_milestone_id uuid references published_milestones (id) on delete restrict,
  add constraint quiz_attempts_milestone_shape_check
    check (not (milestone_id is not null and published_milestone_id is not null));

create index quiz_attempts_published_milestone_idx
  on quiz_attempts (enrollment_id, published_milestone_id, submitted_at desc);

commit;
