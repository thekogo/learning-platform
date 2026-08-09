begin;

alter table quiz_attempt_answers
  drop column explanation,
  drop column correct_answer;

commit;
