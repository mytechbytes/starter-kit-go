package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"starterkit/internal/platform/secrets"
)

// PendingStore keeps, briefly, what is waiting to be completed. Each is found by a random token held in a cookie.
type PendingStore interface {
	// Put stores value and returns its token.
	Put(ctx context.Context, kind string, value any, lifetime time.Duration) (string, error)
	// Get fills value, returning ErrNotFound if there is nothing.
	Get(ctx context.Context, kind, token string, value any) error
	// Take is Get that also removes, in one step: only one caller gets it.
	Take(ctx context.Context, kind, token string, value any) error
}

// RedisPending keeps them in Redis, under a hash of the token.
type RedisPending struct{ Client *redis.Client }

func pendingKey(kind, token string) string {
	return "pending:" + kind + ":" + secretsHex(secrets.HashToken(token))
}

// Put implements PendingStore.
func (r RedisPending) Put(ctx context.Context, kind string, value any, lifetime time.Duration) (string, error) {
	token, err := secrets.NewToken()
	if err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if err := r.Client.Set(ctx, pendingKey(kind, token), encoded, lifetime).Err(); err != nil {
		return "", fmt.Errorf("keep pending %s: %w", kind, err)
	}
	return token, nil
}

func decodePending(result *redis.StringCmd, value any) error {
	encoded, err := result.Bytes()
	if errors.Is(err, redis.Nil) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, value)
}

// Get implements PendingStore.
func (r RedisPending) Get(ctx context.Context, kind, token string, value any) error {
	if token == "" {
		return ErrNotFound
	}
	return decodePending(r.Client.Get(ctx, pendingKey(kind, token)), value)
}

// Take implements PendingStore.
func (r RedisPending) Take(ctx context.Context, kind, token string, value any) error {
	if token == "" {
		return ErrNotFound
	}
	return decodePending(r.Client.GetDel(ctx, pendingKey(kind, token)), value)
}
