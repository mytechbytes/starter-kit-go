-- name: InsertSession :exec
-- A new sign-in starts in the team last looked at. What someone else chose while viewing the account does not count.
INSERT INTO user_sessions (id, user_id, auth_method, remember, ip, user_agent, browser, os, device, expires_at, mfa_verified_at,
    impersonator_id, impersonator_session_id, active_team_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
    (SELECT s.active_team_id FROM user_sessions s
     WHERE s.user_id = $2 AND s.active_team_id IS NOT NULL AND s.auth_method <> 'support'
     ORDER BY s.last_active_at DESC, s.id DESC LIMIT 1));

-- name: SetActiveTeam :exec
UPDATE user_sessions SET active_team_id = sqlc.arg(team_id)::uuid WHERE id = sqlc.arg(id) AND revoked_at IS NULL;

-- name: InsertRefreshToken :exec
INSERT INTO refresh_tokens (id, session_id, token_hash, previous_id, expires_at) VALUES ($1, $2, $3, $4, $5);

-- name: LockRefreshToken :one
-- Held until the transaction ends, so that two uses of one token are judged one after the other.
SELECT t.id, t.session_id, t.used_at, t.expires_at,
       s.user_id, s.remember, s.last_active_at, s.expires_at AS session_expires_at, s.revoked_at
FROM refresh_tokens t
JOIN user_sessions s ON s.id = t.session_id
WHERE t.token_hash = $1
FOR UPDATE OF t, s;

-- name: UseRefreshToken :exec
UPDATE refresh_tokens SET used_at = now() WHERE id = $1;

-- name: GetSession :one
SELECT id, user_id, remember, active_team_id, last_active_at, expires_at, revoked_at, created_at, impersonator_id, impersonator_session_id
FROM user_sessions WHERE id = $1;

-- name: TouchSession :exec
UPDATE user_sessions SET last_active_at = now() WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeSession :execrows
UPDATE user_sessions SET revoked_at = now(), revoke_reason = $2 WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeSessionsOfUser :many
UPDATE user_sessions SET revoked_at = now(), revoke_reason = $2
WHERE user_id = $1 AND revoked_at IS NULL
RETURNING id;

-- name: InsertLogin :exec
INSERT INTO login_history (id, user_id, identifier_hash, method, success, failure_reason, ip, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: SuccessfulAgents :many
-- The browsers an account has signed in with, newest first.
SELECT user_agent FROM login_history
WHERE user_id = sqlc.arg(user_id)::uuid AND success
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: ListRunningSessions :many
SELECT id, auth_method, remember, ip, user_agent, created_at, last_active_at, expires_at
FROM user_sessions
-- A view by someone else is not one of the person's own sign-ins.
WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > now() AND auth_method <> 'support'
ORDER BY last_active_at DESC, id DESC;

-- name: RevokeOtherSessions :many
UPDATE user_sessions SET revoked_at = now(), revoke_reason = sqlc.arg(reason)::text
WHERE user_id = sqlc.arg(user_id) AND id <> sqlc.arg(keep) AND revoked_at IS NULL
RETURNING id;

-- name: ListLogins :many
SELECT id, method, success, failure_reason, ip, user_agent, created_at
FROM login_history
WHERE user_id = sqlc.arg(user_id)::uuid AND (sqlc.narg(success)::boolean IS NULL OR success = sqlc.narg(success)::boolean)
ORDER BY CASE WHEN sqlc.arg(ascending)::boolean THEN created_at END ASC, created_at DESC, id DESC
LIMIT sqlc.arg(max_rows)::int OFFSET sqlc.arg(skip)::int;

-- name: CountLogins :one
SELECT count(*) FROM login_history
WHERE user_id = sqlc.arg(user_id)::uuid AND (sqlc.narg(success)::boolean IS NULL OR success = sqlc.narg(success)::boolean);

-- name: DeleteSessionsOfUser :exec
DELETE FROM user_sessions WHERE user_id = $1;

-- name: DeleteLoginsOfUser :exec
DELETE FROM login_history WHERE user_id = sqlc.arg(user_id)::uuid;

-- name: GetTOTP :one
SELECT totp_secret_encrypted, totp_enabled_at, totp_last_step FROM user_security_settings WHERE user_id = $1;

-- name: ListSealedTOTP :many
SELECT user_id, totp_secret_encrypted FROM user_security_settings WHERE user_id > sqlc.arg(after)::uuid ORDER BY user_id LIMIT sqlc.arg(max_rows)::int;

-- name: ReplaceTOTPSecret :execrows
UPDATE user_security_settings SET totp_secret_encrypted = sqlc.arg(value)::bytea
WHERE user_id = sqlc.arg(user_id) AND totp_secret_encrypted = sqlc.arg(old)::bytea;

-- name: InsertTOTP :exec
INSERT INTO user_security_settings (user_id, totp_secret_encrypted, totp_last_step) VALUES ($1, $2, $3);

-- name: ClaimTOTPStep :execrows
-- Succeeds once for each time step, however many requests try it together.
UPDATE user_security_settings SET totp_last_step = $2 WHERE user_id = $1 AND totp_last_step < $2;

-- name: DeleteTOTP :execrows
DELETE FROM user_security_settings WHERE user_id = $1;

-- name: InsertRecoveryCode :exec
INSERT INTO mfa_recovery_codes (id, user_id, code_hash) VALUES ($1, $2, $3);

-- name: UseRecoveryCode :execrows
UPDATE mfa_recovery_codes SET used_at = now() WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL;

-- name: CountRecoveryCodes :one
SELECT count(*) FROM mfa_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: DeleteRecoveryCodes :exec
DELETE FROM mfa_recovery_codes WHERE user_id = $1;

-- name: PruneSessions :execrows
-- Their refresh tokens go with them.
DELETE FROM user_sessions WHERE expires_at < $1;

-- name: PruneLogins :execrows
DELETE FROM login_history WHERE created_at < $1;
