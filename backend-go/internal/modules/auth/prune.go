package auth

import (
	"context"
	"time"
)

// PruneCodes removes the records of codes sent to mobile numbers before a time.
func (s *Service) PruneCodes(ctx context.Context, before time.Time) (int64, error) {
	return s.o.Repository.PruneCodes(ctx, before)
}

// PruneLinks removes the emailed links that ran out before a time, used or not.
func (s *Service) PruneLinks(ctx context.Context, before time.Time) (int64, error) {
	return s.o.Repository.PruneLinks(ctx, before)
}
