-- name: SetPasswordHash :exec
INSERT INTO user_credentials (user_id, password_hash)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET password_hash = EXCLUDED.password_hash, changed_at = now();

-- name: GetPasswordHash :one
SELECT password_hash FROM user_credentials WHERE user_id = $1;

-- name: EndEmailVerifications :exec
-- A newer link replaces the older.
UPDATE email_verifications SET used_at = now() WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL;

-- name: InsertEmailVerification :exec
INSERT INTO email_verifications (id, user_id, email, purpose, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: FindEmailVerification :one
SELECT id, user_id, email, purpose
FROM email_verifications
WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now();

-- name: UseEmailVerification :execrows
UPDATE email_verifications SET used_at = now() WHERE id = $1 AND used_at IS NULL AND expires_at > now();

-- name: EndPasswordResets :exec
UPDATE password_resets SET used_at = now() WHERE user_id = $1 AND used_at IS NULL;

-- name: InsertPasswordReset :exec
INSERT INTO password_resets (id, user_id, token_hash, expires_at) VALUES ($1, $2, $3, $4);

-- name: FindPasswordReset :one
SELECT id, user_id FROM password_resets WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now();

-- name: UsePasswordReset :execrows
UPDATE password_resets SET used_at = now() WHERE id = $1 AND used_at IS NULL AND expires_at > now();

-- name: FindIdentity :one
SELECT id, user_id, provider FROM user_identities WHERE issuer = $1 AND subject = $2;

-- name: InsertIdentity :exec
INSERT INTO user_identities (id, user_id, provider, issuer, subject, email, email_verified, last_used_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now());

-- name: TouchIdentity :exec
UPDATE user_identities SET last_used_at = now(), email = $2, email_verified = $3 WHERE id = $1;

-- name: DeleteIdentitiesOfUser :exec
DELETE FROM user_identities WHERE user_id = $1;

-- name: InsertConsent :exec
INSERT INTO consents (id, user_id, document, version, ip)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, document, version) DO NOTHING;

-- name: InsertOTPRecord :exec
INSERT INTO otp_verifications (id, user_id, purpose, phone, status, ip, expires_at)
VALUES ($1, $2, $3, $4, 'sent', $5, $6);

-- name: UpdateOTPRecord :exec
-- The newest code asked for this number is the one that was tried.
UPDATE otp_verifications
SET status = sqlc.arg(status), attempts = attempts + 1,
    verified_at = CASE WHEN sqlc.arg(status) = 'verified' THEN now() END
WHERE id = (
    SELECT id FROM otp_verifications o WHERE o.phone = sqlc.arg(phone) AND o.purpose = sqlc.arg(purpose) AND o.status = 'sent'
    ORDER BY o.created_at DESC LIMIT 1
);

-- name: DeletePassword :exec
DELETE FROM user_credentials WHERE user_id = $1;

-- name: FindOpenEmailVerification :one
SELECT id, user_id, email, purpose FROM email_verifications
WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now();

-- name: ListIdentities :many
SELECT provider, email, created_at, last_used_at FROM user_identities WHERE user_id = $1 ORDER BY created_at, provider;

-- name: DeleteIdentity :execrows
DELETE FROM user_identities WHERE user_id = $1 AND provider = $2;

-- name: ListConsents :many
SELECT document, version, accepted_at FROM consents WHERE user_id = $1 ORDER BY accepted_at, document;

-- name: DeleteEmailVerificationsOfUser :exec
DELETE FROM email_verifications WHERE user_id = $1;

-- name: DeletePasswordResetsOfUser :exec
DELETE FROM password_resets WHERE user_id = $1;

-- name: DeleteOTPRecordsOfUser :exec
DELETE FROM otp_verifications WHERE user_id = sqlc.arg(user_id)::uuid OR phone = sqlc.arg(phone)::text;

-- name: ForgetConsentAddresses :exec
UPDATE consents SET ip = NULL WHERE user_id = $1;

-- name: EndInvitations :exec
-- A newer invitation replaces the older.
UPDATE user_invitations SET revoked_at = now() WHERE user_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: InsertInvitation :exec
INSERT INTO user_invitations (id, user_id, invited_by, token_hash, expires_at) VALUES ($1, $2, $3, $4, $5);

-- name: FindInvitation :one
SELECT id, user_id FROM user_invitations
WHERE token_hash = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now();

-- name: UseInvitation :execrows
UPDATE user_invitations SET accepted_at = now()
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now();

-- name: EraseInvitations :exec
DELETE FROM user_invitations WHERE user_id = $1;

-- name: PruneCodes :execrows
DELETE FROM otp_verifications WHERE created_at < $1;

-- name: PruneEmailLinks :execrows
DELETE FROM email_verifications WHERE expires_at < $1;

-- name: PrunePasswordResets :execrows
DELETE FROM password_resets WHERE expires_at < $1;

-- name: PrunePlatformInvitations :execrows
DELETE FROM user_invitations WHERE expires_at < $1;

-- name: ListPasskeys :many
SELECT id, user_id, name, credential_id, credential, synced, created_at, last_used_at
FROM user_passkeys WHERE user_id = $1 ORDER BY created_at, id;

-- name: InsertPasskey :exec
INSERT INTO user_passkeys (id, user_id, name, credential_id, credential, synced) VALUES ($1, $2, $3, $4, $5, $6);

-- name: UsePasskey :exec
UPDATE user_passkeys SET credential = sqlc.arg(credential), synced = sqlc.arg(synced), last_used_at = now()
WHERE user_id = sqlc.arg(user_id) AND credential_id = sqlc.arg(credential_id);

-- name: DeletePasskey :execrows
DELETE FROM user_passkeys WHERE user_id = sqlc.arg(user_id) AND id = sqlc.arg(id);

-- name: DeletePasskeysOfUser :exec
DELETE FROM user_passkeys WHERE user_id = $1;
