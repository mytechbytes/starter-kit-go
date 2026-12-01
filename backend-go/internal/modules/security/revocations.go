package security

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// RedisRevocations keeps the marks in Redis.
type RedisRevocations struct{ Client *redis.Client }

func revokedKey(id uuid.UUID) string { return "session:revoked:" + id.String() }

// Mark implements Revocations.
func (r RedisRevocations) Mark(ctx context.Context, sessionID uuid.UUID, keep time.Duration) error {
	return r.Client.Set(ctx, revokedKey(sessionID), 1, keep).Err()
}

// Revoked implements Revocations.
func (r RedisRevocations) Revoked(ctx context.Context, sessionID uuid.UUID) (bool, error) {
	n, err := r.Client.Exists(ctx, revokedKey(sessionID)).Result()
	return n > 0, err
}

// FirstSight implements Revocations.
func (r RedisRevocations) FirstSight(ctx context.Context, sessionID uuid.UUID, period time.Duration) (bool, error) {
	return r.Client.SetNX(ctx, "session:seen:"+sessionID.String(), 1, period).Result()
}
