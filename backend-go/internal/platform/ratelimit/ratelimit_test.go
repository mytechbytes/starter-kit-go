package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/testsupport"
)

func TestTriesAreCountedUntilTheWindowEnds(t *testing.T) {
	ctx := context.Background()
	limiter := ratelimit.New(testsupport.Redis(t))
	rule := ratelimit.Rule{Name: "test", Max: 2, Window: time.Second}
	hit := func(subject string) (bool, time.Duration) {
		t.Helper()
		allowed, wait, err := limiter.Hit(ctx, rule, subject)
		if err != nil {
			t.Fatal(err)
		}
		return allowed, wait
	}
	reached := func(subject string) bool {
		t.Helper()
		full, _, err := limiter.Reached(ctx, rule, subject)
		if err != nil {
			t.Fatal(err)
		}
		return full
	}
	if reached("sam") {
		t.Error("full before any try")
	}
	for range 2 {
		if allowed, _ := hit("sam"); !allowed {
			t.Fatal("refused within the rule")
		}
	}
	if !reached("sam") {
		t.Error("not full after the last allowed try")
	}
	if allowed, wait := hit("sam"); allowed || wait <= 0 || wait > time.Second {
		t.Errorf("allowed %v, wait %v", allowed, wait)
	}
	if allowed, _ := hit("another"); !allowed {
		t.Error("one subject's tries counted against another")
	}
	if err := limiter.Reset(ctx, rule, "sam"); err != nil {
		t.Fatal(err)
	}
	if allowed, _ := hit("sam"); !allowed {
		t.Error("still refused after a reset")
	}
	hit("sam")
	time.Sleep(1100 * time.Millisecond)
	if allowed, _ := hit("sam"); !allowed {
		t.Error("still refused after the window")
	}
}

// A limit that cannot be asked is not a limit passed.
func TestWithoutRedisNothingIsAllowed(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	limiter := ratelimit.New(client)
	rule := ratelimit.Rule{Name: "test", Max: 2, Window: time.Second}
	if allowed, _, err := limiter.Hit(context.Background(), rule, "sam"); err == nil || allowed {
		t.Errorf("allowed %v, err %v", allowed, err)
	}
	if _, _, err := limiter.Reached(context.Background(), rule, "sam"); err == nil {
		t.Error("answered without asking")
	}
}
