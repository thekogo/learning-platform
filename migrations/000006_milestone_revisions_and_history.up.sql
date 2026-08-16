-- ADR-0005: an optimistic revision counter on Milestones and Quizzes,
-- independently, plus a snapshot-before-write history ring buffer for
-- Milestones. See docs/adr/0005-optimistic-revision-alongside-pessimistic-locking.md.
begin;

alter table milestones add column revision int not null default 1;
alter table quizzes    add column revision int not null default 1;

-- "references" is a reserved word, hence references_json rather than
-- references. Snapshots hold the Milestone's editable content as it read just
-- before an overwriting write, so restore_milestone_version has something to
-- restore to. Capped to the newest 10 per Milestone in application code.
create table milestone_history (
  id              uuid primary key default gen_random_uuid(),
  milestone_id    uuid not null references milestones (id) on delete cascade,
  title           text not null,
  body            text not null default '',
  references_json jsonb not null default '[]'::jsonb,
  captured_at     timestamptz not null default now()
);

create index milestone_history_milestone_idx
  on milestone_history (milestone_id, captured_at desc);

commit;
