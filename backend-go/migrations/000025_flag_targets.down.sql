BEGIN;

-- A flag meant for some would become one for everyone, so it is switched off first.
UPDATE feature_flags SET enabled = false WHERE targeted;
ALTER TABLE feature_flags DROP COLUMN targeted, DROP COLUMN plan_ids, DROP COLUMN team_ids, DROP COLUMN percent;

COMMIT;
