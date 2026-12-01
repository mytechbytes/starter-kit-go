BEGIN;

-- A flag that is on for some teams only: those named, those on a plan named, and a share of all of them.
ALTER TABLE feature_flags
    ADD COLUMN targeted boolean  NOT NULL DEFAULT false,
    ADD COLUMN plan_ids uuid[]   NOT NULL DEFAULT '{}' CHECK (cardinality(plan_ids) <= 100),
    ADD COLUMN team_ids uuid[]   NOT NULL DEFAULT '{}' CHECK (cardinality(team_ids) <= 100),
    ADD COLUMN percent  smallint NOT NULL DEFAULT 0 CHECK (percent BETWEEN 0 AND 100);

COMMIT;
