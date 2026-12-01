package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"starterkit/internal/platform/push"
)

func environment(env string) func(string) string {
	values := map[string]string{
		"APP_ENV": env, "APP_ORIGIN": "https://app.example.com", "SEED_PASSWORD": "a-long-enough-password",
		"DATABASE_URL": "postgres://nobody@127.0.0.1:1/none", "REDIS_URL": "redis://127.0.0.1:1/0",
		"AUTH_SECRET": strings.Repeat("s", 32), "ENCRYPTION_KEY": strings.Repeat("ab", 32),
		"SMTP_HOST": "mail.example.com", "MAIL_FROM": "no-reply@example.com",
	}
	return func(name string) string { return values[name] }
}

// Neither of these may reach the database in production.
func TestDangerousCommandsAreRefusedInProduction(t *testing.T) {
	for _, args := range [][]string{{"seed"}, {"migrate", "down", "all"}} {
		err := run(context.Background(), args, environment("production"), io.Discard)
		if err == nil || !strings.Contains(err.Error(), "production") {
			t.Errorf("%v: err = %v, want a refusal", args, err)
		}
	}
}

func TestCommandMistakes(t *testing.T) {
	for _, args := range [][]string{{"nonsense"}, {"migrate"}, {"migrate", "down"}, {"migrate", "down", "0"}, {"migrate", "sideways"}} {
		if err := run(context.Background(), args, environment("development"), io.Discard); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

// Making a key needs no settings at all, and each is new.
func TestAPushKeyIsMade(t *testing.T) {
	made := func() string {
		var out safe
		if err := run(context.Background(), []string{"push-key"}, func(string) string { return "" }, &out); err != nil {
			t.Fatal(err)
		}
		key, found := strings.CutPrefix(strings.TrimSpace(out.String()), "WEB_PUSH_PRIVATE_KEY=")
		if _, err := push.ParseKeys(key); !found || err != nil {
			t.Fatalf("%q: %v", out.String(), err)
		}
		return key
	}
	if made() == made() {
		t.Error("the same key twice")
	}
}
