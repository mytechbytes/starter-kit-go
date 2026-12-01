package app

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"starterkit/internal/modules/translations"
	"starterkit/internal/modules/users"
	"starterkit/internal/shared/requestmeta"
)

// readers says which language each message is written in: a person's own where there is a person, and otherwise the one
// asked for by whoever is causing it, as with a code sent to a number that has no account yet.
type readers struct {
	users    *users.Service
	wordings *translations.Service
}

// For implements notifications.Languages.
func (r readers) For(ctx context.Context, userID *uuid.UUID) (string, error) {
	if userID != nil {
		profile, err := r.users.Profile(ctx, *userID)
		if err == nil {
			offered, err := r.wordings.Offered(ctx)
			if err != nil || !slices.Contains(offered, profile.Language) {
				return translations.Source, err
			}
			return profile.Language, nil
		}
		if !errors.Is(err, users.ErrNotFound) {
			return "", err
		}
	}
	return r.wordings.Choose(ctx, requestmeta.From(ctx).Accepts), nil
}

// Say implements notifications.Languages.
func (r readers) Say(ctx context.Context, language, phrase string) string {
	return r.wordings.Say(ctx, language, phrase)
}

// Known implements notifications.Languages.
func (r readers) Known(ctx context.Context, language string) (bool, error) {
	return r.wordings.Known(ctx, language)
}
