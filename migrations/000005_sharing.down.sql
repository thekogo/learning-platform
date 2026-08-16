begin;

drop index if exists quiz_attempts_published_milestone_idx;
alter table quiz_attempts
  drop constraint if exists quiz_attempts_milestone_shape_check,
  drop column if exists published_milestone_id,
  drop column if exists published_quiz_id;

drop index if exists milestone_progress_enrollment_published_milestone_idx;
drop index if exists milestone_progress_enrollment_milestone_idx;
alter table milestone_progress
  drop constraint if exists milestone_progress_milestone_shape_check,
  add constraint milestone_progress_enrollment_milestone_key unique (enrollment_id, milestone_id),
  drop column if exists published_milestone_id,
  alter column milestone_id set not null;

alter table enrollments drop column if exists published_version_id;

drop table if exists published_quiz_choices;
drop table if exists published_quiz_questions;
drop table if exists published_quizzes;
drop table if exists published_references;
drop table if exists published_milestones;
drop table if exists published_versions;

commit;
