package notifications

import (
	"context"
	"time"
)

// Prune removes the records of messages from before a time that are finished with.
func (d Dispatcher) Prune(ctx context.Context, before time.Time) (int64, error) {
	return d.Repository.Prune(ctx, before)
}

// Prune removes notifications from before a time, and deleted ones from before another.
func (c *Center) Prune(ctx context.Context, before, deletedBefore time.Time) (int64, error) {
	return c.Inbox.Prune(ctx, before, deletedBefore)
}
