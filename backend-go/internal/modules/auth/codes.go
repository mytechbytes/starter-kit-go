package auth

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// CodeCheck is what trying a code found.
type CodeCheck int

const (
	CodeMissing CodeCheck = iota // none waiting: never sent, used or out of date
	CodeRight
	CodeWrong
	CodeSpent // wrong, and that was the last try
)

// CodeStore keeps the code waiting for each number, hashed.
type CodeStore interface {
	// Put replaces any code waiting for the number.
	Put(ctx context.Context, key string, hash []byte, lifetime time.Duration) error
	// Check tries a code. A right one is removed, as is one tried too often; remaining counts the tries left.
	Check(ctx context.Context, key string, hash []byte, maxTries int) (result CodeCheck, remaining int, err error)
}

// RedisCodes keeps codes in Redis.
type RedisCodes struct{ Client *redis.Client }

// Put implements CodeStore.
func (r RedisCodes) Put(ctx context.Context, key string, hash []byte, lifetime time.Duration) error {
	_, err := r.Client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, "otp:"+key)
		p.HSet(ctx, "otp:"+key, "hash", hex.EncodeToString(hash), "tries", 0)
		p.PExpire(ctx, "otp:"+key, lifetime)
		return nil
	})
	if err != nil {
		return fmt.Errorf("keep code: %w", err)
	}
	return nil
}

// One step, so that tries made at once are each counted and a right code is accepted once.
var checkCode = redis.NewScript(`
local stored = redis.call('HGET', KEYS[1], 'hash')
if not stored then return {0, 0} end
if stored == ARGV[1] then
  redis.call('DEL', KEYS[1])
  return {1, 0}
end
local left = tonumber(ARGV[2]) - redis.call('HINCRBY', KEYS[1], 'tries', 1)
if left <= 0 then
  redis.call('DEL', KEYS[1])
  return {3, 0}
end
return {2, left}`)

// Check implements CodeStore.
func (r RedisCodes) Check(ctx context.Context, key string, hash []byte, maxTries int) (CodeCheck, int, error) {
	result, err := checkCode.Run(ctx, r.Client, []string{"otp:" + key}, hex.EncodeToString(hash), maxTries).Int64Slice()
	if err != nil {
		return CodeMissing, 0, fmt.Errorf("check code: %w", err)
	}
	return CodeCheck(result[0]), int(result[1]), nil
}
