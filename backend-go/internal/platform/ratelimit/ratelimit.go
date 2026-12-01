// Package ratelimit counts how often something is tried, across every instance of the server.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Rule allows Max tries in each Window.
type Rule struct {
	Name   string
	Max    int
	Window time.Duration
}

// Limiter keeps counts in Redis. When Redis cannot be asked it reports an error, and callers refuse: a limit that
// vanishes under load is no limit.
type Limiter struct{ client *redis.Client }

// New returns a Limiter.
func New(client *redis.Client) *Limiter { return &Limiter{client: client} }

// Counts one try and gives the count and the milliseconds until it starts again. In one step, so that a count can never
// be left without an end.
var hit = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}`)

func key(rule Rule, subject string) string { return "limit:" + rule.Name + ":" + subject }

// Hit counts a try and reports whether it is within the rule; if not, how long to wait.
func (l *Limiter) Hit(ctx context.Context, rule Rule, subject string) (allowed bool, wait time.Duration, err error) {
	result, err := hit.Run(ctx, l.client, []string{key(rule, subject)}, rule.Window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("rate limit %s: %w", rule.Name, err)
	}
	if result[0] <= int64(rule.Max) {
		return true, 0, nil
	}
	return false, time.Duration(result[1]) * time.Millisecond, nil
}

// Reached reports, without counting, whether the rule's tries are used up.
func (l *Limiter) Reached(ctx context.Context, rule Rule, subject string) (reached bool, wait time.Duration, err error) {
	pipe := l.client.Pipeline()
	count := pipe.Get(ctx, key(rule, subject))
	ttl := pipe.PTTL(ctx, key(rule, subject))
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return false, 0, fmt.Errorf("rate limit %s: %w", rule.Name, err)
	}
	n, err := count.Int()
	if err != nil && err != redis.Nil {
		return false, 0, fmt.Errorf("rate limit %s: %w", rule.Name, err)
	}
	if n < rule.Max {
		return false, 0, nil
	}
	return true, ttl.Val(), nil
}

// Reset forgets the tries, such as after a success.
func (l *Limiter) Reset(ctx context.Context, rule Rule, subject string) error {
	return l.client.Del(ctx, key(rule, subject)).Err()
}
