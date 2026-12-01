package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/platform/secrets"
	"starterkit/internal/testsupport"
)

func TestReencryptingMovesWhatIsStoredToTheCurrentKey(t *testing.T) {
	ctx := context.Background()
	database := testsupport.EmptyDatabaseURL(t)
	old, current := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	values := map[string]string{
		"APP_ENV": "test", "APP_ORIGIN": "http://localhost:5180", "DATABASE_URL": database, "REDIS_URL": testsupport.RedisURL(t),
		"AUTH_SECRET": strings.Repeat("s", 32), "ENCRYPTION_KEY": hex.EncodeToString(old),
		"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "SMTP_TLS": "none", "MAIL_FROM": "no-reply@example.com",
		"STORAGE_PATH": t.TempDir(), "SEED_PASSWORD": "a-long-enough-password",
	}
	command := func(args ...string) (string, error) {
		out := &safe{}
		err := run(ctx, args, func(name string) string { return values[name] }, out)
		return out.String(), err
	}
	for _, args := range [][]string{{"migrate", "up"}, {"seed"}} {
		if out, err := command(args...); err != nil {
			t.Fatal(err, out)
		}
	}
	conn, err := pgx.Connect(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	box, err := secrets.NewBox(old)
	if err != nil {
		t.Fatal(err)
	}
	var user uuid.UUID
	if err := conn.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	delivery := uuid.New()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO user_security_settings (user_id, totp_secret_encrypted, totp_last_step) VALUES ($1, $2, 0)`,
			[]any{user, box.Seal([]byte("authenticator"), user[:])}},
		{`INSERT INTO notification_deliveries (id, channel, destination, event_type, content_encrypted) VALUES ($1, 'email', 'a@example.com', 'x', $2)`,
			[]any{delivery, box.Seal([]byte("message"), delivery[:])}},
	} {
		if _, err := conn.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := command("reencrypt", "now"); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("%v", err)
	}
	// The new key without the old opens nothing, and says so.
	values["ENCRYPTION_KEY"] = hex.EncodeToString(current)
	out, err := command("reencrypt")
	if err == nil || !strings.Contains(err.Error(), "ENCRYPTION_OTHER_KEYS") || !strings.Contains(out, "unreadable: authenticator secrets of record "+user.String()) {
		t.Fatalf("%q %v", out, err)
	}
	values["ENCRYPTION_OTHER_KEYS"] = hex.EncodeToString(old)
	out, err = command("reencrypt")
	if err != nil || !strings.Contains(out, "authenticator secrets: 1 moved") || !strings.Contains(out, "waiting messages: 1 moved") || !strings.Contains(out, "browser subscriptions: 0 moved") {
		t.Fatalf("%q %v", out, err)
	}
	values["ENCRYPTION_OTHER_KEYS"] = ""
	out, err = command("reencrypt")
	if err != nil || !strings.Contains(out, "authenticator secrets: 0 moved to the current key, 1 already under it, 0 unreadable") {
		t.Fatalf("%q %v", out, err)
	}
	for _, key := range [][]byte{old, current} {
		if strings.Contains(out, hex.EncodeToString(key)) {
			t.Error("a key was written out")
		}
	}
}
