begin;

alter table learners
  drop column agent_client_name,
  drop column agent_last_seen_at;

commit;
