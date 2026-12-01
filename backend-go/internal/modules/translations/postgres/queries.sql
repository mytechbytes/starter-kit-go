-- name: Languages :many
SELECT code, name, native_name, enabled FROM languages ORDER BY (code <> 'en'), name;

-- name: InsertLanguage :exec
INSERT INTO languages (code, name, native_name, enabled) VALUES ($1, $2, $3, $4);

-- name: UpdateLanguage :execrows
UPDATE languages SET name = $2, native_name = $3, enabled = $4 WHERE code = $1;

-- name: Entries :many
SELECT platform, language, key, value, updated_by, updated_at FROM translations
WHERE platform = $1 AND language = $2;

-- name: KeysAdded :many
-- Every key of a platform that has wording in any language.
SELECT DISTINCT key FROM translations WHERE platform = $1;

-- name: SetEntry :exec
INSERT INTO translations (platform, language, key, value, updated_by) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (platform, language, key) DO UPDATE SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: DeleteEntry :execrows
DELETE FROM translations WHERE platform = $1 AND language = $2 AND key = $3;

-- name: DeleteKey :execrows
DELETE FROM translations WHERE platform = $1 AND key = $2;
