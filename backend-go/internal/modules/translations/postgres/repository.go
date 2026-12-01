// Package postgres stores languages and changed wording in PostgreSQL.
package postgres

import (
	"context"

	"starterkit/internal/modules/translations"
	"starterkit/internal/platform/database"
)

// Repository implements translations.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository on db.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (r *Repository) queries(ctx context.Context) *Queries { return New(r.db.Conn(ctx)) }

// Languages implements translations.Repository.
func (r *Repository) Languages(ctx context.Context) ([]translations.Language, error) {
	rows, err := r.queries(ctx).Languages(ctx)
	out := make([]translations.Language, len(rows))
	for i, row := range rows {
		out[i] = translations.Language{Code: row.Code, Name: row.Name, NativeName: row.NativeName, Enabled: row.Enabled}
	}
	return out, err
}

// Add implements translations.Repository.
func (r *Repository) Add(ctx context.Context, l translations.Language) error {
	err := r.queries(ctx).InsertLanguage(ctx, InsertLanguageParams{Code: l.Code, Name: l.Name, NativeName: l.NativeName, Enabled: l.Enabled})
	if database.IsUniqueViolation(err, "languages_pkey") {
		return translations.ErrLanguageExists
	}
	return err
}

// Change implements translations.Repository.
func (r *Repository) Change(ctx context.Context, l translations.Language) (bool, error) {
	n, err := r.queries(ctx).UpdateLanguage(ctx, UpdateLanguageParams{Code: l.Code, Name: l.Name, NativeName: l.NativeName, Enabled: l.Enabled})
	return n > 0, err
}

// Entries implements translations.Repository.
func (r *Repository) Entries(ctx context.Context, platform, language string) ([]translations.Entry, error) {
	rows, err := r.queries(ctx).Entries(ctx, EntriesParams{Platform: platform, Language: language})
	out := make([]translations.Entry, len(rows))
	for i, row := range rows {
		out[i] = translations.Entry{
			Platform: row.Platform, Language: row.Language, Key: row.Key, Value: row.Value, UpdatedBy: row.UpdatedBy, UpdatedAt: row.UpdatedAt,
		}
	}
	return out, err
}

// Keys implements translations.Repository.
func (r *Repository) Keys(ctx context.Context, platform string) ([]string, error) {
	return r.queries(ctx).KeysAdded(ctx, platform)
}

// Set implements translations.Repository.
func (r *Repository) Set(ctx context.Context, e translations.Entry) error {
	return r.queries(ctx).SetEntry(ctx, SetEntryParams{
		Platform: e.Platform, Language: e.Language, Key: e.Key, Value: e.Value, UpdatedBy: e.UpdatedBy,
	})
}

// Delete implements translations.Repository.
func (r *Repository) Delete(ctx context.Context, platform, language, key string) (bool, error) {
	n, err := r.queries(ctx).DeleteEntry(ctx, DeleteEntryParams{Platform: platform, Language: language, Key: key})
	return n > 0, err
}

// DeleteKey implements translations.Repository.
func (r *Repository) DeleteKey(ctx context.Context, platform, key string) (bool, error) {
	n, err := r.queries(ctx).DeleteKey(ctx, DeleteKeyParams{Platform: platform, Key: key})
	return n > 0, err
}
