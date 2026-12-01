package postgres

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/modules/auth"
	"starterkit/internal/platform/database"
)

// Passkeys implements auth.Repository.
func (r *Repository) Passkeys(ctx context.Context, userID uuid.UUID) ([]auth.Passkey, error) {
	rows, err := r.queries(ctx).ListPasskeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]auth.Passkey, len(rows))
	for i, row := range rows {
		out[i] = auth.Passkey{
			ID: row.ID, UserID: row.UserID, Name: row.Name, CredentialID: row.CredentialID, Data: row.Credential,
			Synced: row.Synced, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt,
		}
	}
	return out, nil
}

// AddPasskey implements auth.Repository.
func (r *Repository) AddPasskey(ctx context.Context, p auth.Passkey) error {
	err := r.queries(ctx).InsertPasskey(ctx, InsertPasskeyParams{
		ID: p.ID, UserID: p.UserID, Name: p.Name, CredentialID: p.CredentialID, Credential: p.Data, Synced: p.Synced,
	})
	if database.IsUniqueViolation(err, "user_passkeys_credential_key") {
		return auth.ErrPasskeyTaken
	}
	return err
}

// UsePasskey implements auth.Repository.
func (r *Repository) UsePasskey(ctx context.Context, userID uuid.UUID, credentialID, data []byte, synced bool) error {
	return r.queries(ctx).UsePasskey(ctx, UsePasskeyParams{UserID: userID, CredentialID: credentialID, Credential: data, Synced: synced})
}

// RemovePasskey implements auth.Repository.
func (r *Repository) RemovePasskey(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	n, err := r.queries(ctx).DeletePasskey(ctx, DeletePasskeyParams{UserID: userID, ID: id})
	return n > 0, err
}

// RemovePasskeys implements auth.Repository.
func (r *Repository) RemovePasskeys(ctx context.Context, userID uuid.UUID) error {
	return r.queries(ctx).DeletePasskeysOfUser(ctx, userID)
}
