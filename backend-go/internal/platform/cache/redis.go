// Package cache connects to Redis.
package cache

import (
	"context"
	"errors"

	"github.com/redis/go-redis/v9"
)

// Open makes a client. It does not wait for the server: readiness reports whether it can be reached.
func Open(url string) (*redis.Client, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		// The parser's message can repeat the address, password included.
		return nil, errors.New("REDIS_URL is not a Redis address")
	}
	return redis.NewClient(options), nil
}

// Ping reports whether the server answers.
func Ping(client *redis.Client) func(context.Context) error {
	return func(ctx context.Context) error { return client.Ping(ctx).Err() }
}
