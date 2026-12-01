BEGIN;

-- The first-run checklists a person has put away: their own, which names no team, and those of teams.
CREATE TABLE onboarding_dismissals (
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    team_id      uuid        REFERENCES teams (id) ON DELETE CASCADE,
    dismissed_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT onboarding_dismissals_once UNIQUE NULLS NOT DISTINCT (user_id, team_id)
);

COMMIT;
