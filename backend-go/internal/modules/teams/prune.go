package teams

import (
	"context"
	"time"
)

// PruneInvitations removes invitations that were answered, cancelled or ran out before a time.
func (s *Service) PruneInvitations(ctx context.Context, before time.Time) (int64, error) {
	return s.o.Repository.PruneInvitations(ctx, before)
}
