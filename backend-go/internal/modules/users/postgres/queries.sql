-- name: CreateUser :one
INSERT INTO users (id, email, email_verified_at, phone, phone_verified_at, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING created_at;

-- name: CreateProfile :exec
INSERT INTO user_profiles (user_id, first_name, last_name, display_name, designation, company, country, timezone, language)
VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE(NULLIF(sqlc.arg(timezone)::text, ''), 'UTC'),
    COALESCE(NULLIF(sqlc.arg(language)::text, ''), 'en'));

-- name: UpdateProfileNames :exec
UPDATE user_profiles
SET first_name = $2, last_name = $3, display_name = $4, designation = $5, company = $6, country = $7
WHERE user_id = $1;

-- name: GetAccount :one
SELECT u.id, u.email, u.email_verified_at, u.phone, u.status, u.last_active_at, u.created_at,
       p.first_name, p.last_name, p.display_name, p.designation, p.avatar_file_id
FROM users u
JOIN user_profiles p ON p.user_id = u.id
WHERE u.id = $1 AND u.deleted_at IS NULL;

-- name: FindAccountByEmail :one
SELECT u.id, u.email, u.email_verified_at, u.phone, u.status, u.last_active_at, u.created_at,
       p.first_name, p.last_name, p.display_name, p.designation, p.avatar_file_id
FROM users u
JOIN user_profiles p ON p.user_id = u.id
WHERE lower(u.email) = lower(sqlc.arg(email)::text) AND u.deleted_at IS NULL;

-- name: FindAccountByPhone :one
SELECT u.id, u.email, u.email_verified_at, u.phone, u.status, u.last_active_at, u.created_at,
       p.first_name, p.last_name, p.display_name, p.designation, p.avatar_file_id
FROM users u
JOIN user_profiles p ON p.user_id = u.id
WHERE u.phone = sqlc.arg(phone)::text AND u.deleted_at IS NULL;

-- name: ActivatePending :execrows
UPDATE users SET status = 'active' WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: MarkEmailVerified :execrows
UPDATE users SET email_verified_at = COALESCE(email_verified_at, now())
WHERE id = $1 AND lower(email) = lower(sqlc.arg(email)::text) AND deleted_at IS NULL;

-- name: AttachVerifiedEmail :execrows
UPDATE users SET email = sqlc.arg(email)::text, email_verified_at = now()
WHERE id = $1 AND email IS NULL AND deleted_at IS NULL;

-- name: DiscardPending :execrows
-- A registration never confirmed gives up its address to someone who proves it is theirs.
UPDATE users SET deleted_at = now() WHERE id = $1 AND status = 'pending' AND deleted_at IS NULL;

-- name: TouchActive :exec
UPDATE users SET last_active_at = now() WHERE id = $1;

-- name: ClearPhone :exec
UPDATE users SET phone = NULL, phone_verified_at = NULL WHERE id = $1;

-- name: GetProfile :one
SELECT first_name, last_name, display_name, designation, company, timezone, language, country,
       address, city, postcode, date_of_birth, custom_fields, avatar_file_id
FROM user_profiles WHERE user_id = $1;

-- name: UpdateProfile :exec
UPDATE user_profiles
SET first_name = $2, last_name = $3, display_name = $4, designation = $5, company = $6, timezone = $7,
    language = $8, country = $9, address = $10, city = $11, postcode = $12, date_of_birth = $13, custom_fields = $14
WHERE user_id = $1;

-- name: LockAvatar :one
-- Held until the transaction ends, so that two changes of picture cannot leave one behind.
SELECT avatar_file_id FROM user_profiles WHERE user_id = $1 FOR UPDATE;

-- name: SetAvatar :exec
UPDATE user_profiles SET avatar_file_id = $2 WHERE user_id = $1;

-- name: ChangeEmail :execrows
UPDATE users SET email = sqlc.arg(email)::text, email_verified_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: SetPhone :execrows
UPDATE users SET phone = sqlc.arg(phone)::text, phone_verified_at = now() WHERE id = $1 AND deleted_at IS NULL;

-- name: Deactivate :execrows
UPDATE users SET status = 'deactivated' WHERE id = $1 AND status = 'active' AND deleted_at IS NULL;

-- name: EraseUser :execrows
-- One in use, or one deleted before and kept until now.
UPDATE users
SET email = NULL, email_verified_at = NULL, phone = NULL, phone_verified_at = NULL, status = 'deactivated',
    last_active_at = NULL, deleted_at = COALESCE(deleted_at, now()), erased_at = now()
WHERE id = $1 AND erased_at IS NULL;

-- name: LockDeletedAccount :one
-- An account deleted and not yet erased, held until the transaction ends.
SELECT u.id, u.email, u.email_verified_at, u.phone, u.status, u.last_active_at, u.created_at,
       p.first_name, p.last_name, p.display_name, p.designation, p.avatar_file_id
FROM users u
JOIN user_profiles p ON p.user_id = u.id
WHERE u.id = $1 AND u.deleted_at IS NOT NULL AND u.erased_at IS NULL
FOR UPDATE OF u;

-- name: RestoreUser :execrows
UPDATE users
SET deleted_at = NULL, status = sqlc.arg(status)::text,
    email_verified_at = CASE WHEN sqlc.arg(status)::text = 'invited' THEN NULL ELSE email_verified_at END
WHERE id = $1 AND deleted_at IS NOT NULL AND erased_at IS NULL;

-- name: EraseProfile :exec
UPDATE user_profiles
SET first_name = '', last_name = '', display_name = 'Deleted user', designation = NULL, company = NULL,
    timezone = 'UTC', language = 'en', country = NULL, address = NULL, city = NULL, postcode = NULL,
    date_of_birth = NULL, custom_fields = '{}', avatar_file_id = NULL
WHERE user_id = $1;

-- name: SetInvitedEmail :execrows
UPDATE users SET email = sqlc.arg(email)::text, email_verified_at = NULL
WHERE id = $1 AND status = 'invited' AND deleted_at IS NULL;

-- name: AcceptInvited :execrows
UPDATE users SET status = 'active', email_verified_at = now() WHERE id = $1 AND status = 'invited' AND deleted_at IS NULL;

-- name: SetLanguage :exec
UPDATE user_profiles SET language = $2 WHERE user_id = $1;

-- name: SetDisplayName :exec
UPDATE user_profiles SET display_name = $2 WHERE user_id = $1;

-- name: SetStatus :execrows
UPDATE users SET status = sqlc.arg(to_status)
WHERE id = sqlc.arg(id) AND status = ANY(sqlc.arg(from_statuses)::text[]) AND deleted_at IS NULL;

-- name: SoftDeleteUser :execrows
UPDATE users SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL;
