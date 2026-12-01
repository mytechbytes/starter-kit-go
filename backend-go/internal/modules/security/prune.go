package security

import (
	"context"
	"time"
)

// PruneSessions removes the sessions whose time ran out before a time, with their refresh tokens.
func (s *Service) PruneSessions(ctx context.Context, before time.Time) (int64, error) {
	return s.Repository.PruneSessions(ctx, before)
}

// PruneLogins removes the sign-in history from before a time.
func (s *Service) PruneLogins(ctx context.Context, before time.Time) (int64, error) {
	return s.Repository.PruneLogins(ctx, before)
}
