BEGIN;

-- Requests a team's API keys have made in each month, for a plan that limits them.
CREATE TABLE team_api_requests (
    team_id  uuid    NOT NULL REFERENCES teams (id) ON DELETE CASCADE,
    month    date    NOT NULL,
    requests bigint  NOT NULL CHECK (requests >= 0),
    PRIMARY KEY (team_id, month)
);

COMMIT;
