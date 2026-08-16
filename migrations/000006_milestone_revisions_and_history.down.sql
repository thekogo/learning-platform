begin;
drop table if exists milestone_history;
alter table quizzes    drop column revision;
alter table milestones drop column revision;
commit;
