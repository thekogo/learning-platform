begin;

drop table if exists validation_rejections;
drop table if exists agent_write_requests;
drop table if exists quiz_attempt_answers;
drop table if exists quiz_attempts;
drop table if exists milestone_progress;
drop table if exists enrollments;
drop table if exists quiz_choices;
drop table if exists quiz_questions;
drop table if exists quizzes;
drop table if exists milestone_references;
drop table if exists milestones;
drop table if exists roadmaps;
drop table if exists learners;

drop function if exists set_updated_at();

commit;
