package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/notifications"
)

// Templates stores changed wording in PostgreSQL.
type Templates struct{ *Repository }

// Template implements notifications.TemplateRepository.
func (r Templates) Template(ctx context.Context, key notifications.Key, locale string) (notifications.Override, bool, error) {
	row, err := r.queries(ctx).GetTemplate(ctx, GetTemplateParams{EventType: string(key.Event), Channel: string(key.Channel), Locale: locale})
	if errors.Is(err, pgx.ErrNoRows) {
		return notifications.Override{}, false, nil
	}
	if err != nil {
		return notifications.Override{}, false, err
	}
	return notifications.Override{Wording: notifications.Wording{Subject: row.Subject, Body: row.Body}, UpdatedAt: row.UpdatedAt}, true, nil
}

// Templates implements notifications.TemplateRepository.
func (r Templates) Templates(ctx context.Context, locale string) (map[notifications.Key]notifications.Override, error) {
	rows, err := r.queries(ctx).ListTemplates(ctx, locale)
	if err != nil {
		return nil, err
	}
	out := make(map[notifications.Key]notifications.Override, len(rows))
	for _, row := range rows {
		key := notifications.Key{Event: notifications.Event(row.EventType), Channel: notifications.Channel(row.Channel)}
		out[key] = notifications.Override{Wording: notifications.Wording{Subject: row.Subject, Body: row.Body}, UpdatedAt: row.UpdatedAt}
	}
	return out, nil
}

// SaveTemplate implements notifications.TemplateRepository.
func (r Templates) SaveTemplate(ctx context.Context, key notifications.Key, locale string, w notifications.Wording, by uuid.UUID) error {
	return r.queries(ctx).SaveTemplate(ctx, SaveTemplateParams{
		EventType: string(key.Event), Channel: string(key.Channel), Locale: locale, Subject: w.Subject, Body: w.Body, UpdatedBy: &by,
	})
}

// DeleteTemplate implements notifications.TemplateRepository.
func (r Templates) DeleteTemplate(ctx context.Context, key notifications.Key, locale string) (bool, error) {
	n, err := r.queries(ctx).DeleteTemplate(ctx, DeleteTemplateParams{EventType: string(key.Event), Channel: string(key.Channel), Locale: locale})
	return n > 0, err
}
