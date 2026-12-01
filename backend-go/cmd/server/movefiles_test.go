package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"starterkit/internal/platform/storage"
	"starterkit/internal/testsupport"
)

// An installation leaves its disk for a bucket, and can go back.
func TestFilesAreCopiedToABucketAndBack(t *testing.T) {
	ctx := context.Background()
	database, redis := testsupport.EmptyDatabaseURL(t), testsupport.RedisURL(t)
	bucket := testsupport.ObjectStorage(t, "copied/")
	folder, address := t.TempDir(), freeAddress(t)
	values := map[string]string{
		"APP_ENV": "test", "APP_ORIGIN": "http://localhost:5180", "DATABASE_URL": database, "REDIS_URL": redis,
		"AUTH_SECRET": strings.Repeat("s", 32), "ENCRYPTION_KEY": strings.Repeat("ab", 32), "HTTP_ADDR": address,
		"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1", "SMTP_TLS": "none", "MAIL_FROM": "no-reply@example.com",
		"STORAGE_PATH": folder, "SEED_PASSWORD": "a-long-enough-password",
	}
	getenv := func(name string) string { return values[name] }
	command := func(args ...string) (string, error) {
		out := &safe{}
		err := run(ctx, args, getenv, out)
		return out.String(), err
	}
	if out, err := command("migrate", "up"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := command("seed"); err != nil {
		t.Fatal(err, out)
	}
	// Two files on record, one of which has its bytes.
	conn, err := pgx.Connect(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	for _, key := range []string{"avatar/here.png", "avatar/lost.png"} {
		if _, err := conn.Exec(ctx, `INSERT INTO files (id, owner_user_id, kind, storage_key, content_type, size_bytes)
			SELECT gen_random_uuid(), id, 'avatar', $1, 'image/png', 7 FROM users LIMIT 1`, key); err != nil {
			t.Fatal(err)
		}
	}
	local, err := storage.NewLocal(folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := local.Put(ctx, "avatar/here.png", []byte("picture")); err != nil {
		t.Fatal(err)
	}

	if _, err := command("copy-files", "to-bucket"); err == nil || !strings.Contains(err.Error(), "S3_") {
		t.Errorf("without a bucket: %v", err)
	}
	for name, value := range map[string]string{
		"S3_ENDPOINT": bucket.Endpoint, "S3_REGION": bucket.Region, "S3_BUCKET": bucket.Bucket, "S3_ACCESS_KEY_ID": bucket.AccessKey,
		"S3_SECRET_ACCESS_KEY": bucket.SecretKey, "S3_PATH_STYLE": "true", "S3_PREFIX": bucket.Prefix,
	} {
		values[name] = value
	}
	for _, wrong := range [][]string{{"copy-files"}, {"copy-files", "up"}} {
		if _, err := command(wrong...); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%v: %v", wrong, err)
		}
	}
	out, err := command("copy-files", "to-bucket")
	if err == nil || !strings.Contains(out, "copied 1, already there 0, missing 1") || !strings.Contains(out, "avatar/lost.png") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := conn.Exec(ctx, `DELETE FROM files WHERE storage_key = 'avatar/lost.png'`); err != nil {
		t.Fatal(err)
	}
	if out, err := command("copy-files", "to-bucket"); err != nil || !strings.Contains(out, "copied 0, already there 1, missing 0") {
		t.Fatalf("%q %v", out, err)
	}
	// The first place keeps its files.
	if _, err := os.Stat(filepath.Join(folder, "avatar", "here.png")); err != nil {
		t.Error(err)
	}
	values["STORAGE_PATH"] = t.TempDir()
	if out, err := command("copy-files", "to-folder"); err != nil || !strings.Contains(out, "copied 1,") {
		t.Fatalf("%q %v", out, err)
	}
	if got, err := os.ReadFile(filepath.Join(values["STORAGE_PATH"], "avatar", "here.png")); err != nil || string(got) != "picture" {
		t.Errorf("%q %v", got, err)
	}

	// The server, keeping files in the bucket, needs no folder and says whether it can use the bucket.
	values["STORAGE_DRIVER"], values["STORAGE_PATH"] = "s3", filepath.Join(t.TempDir(), "never-made")
	ready := func() (int, string) {
		response, err := http.Get("http://" + address + "/readyz")
		if err != nil {
			return 0, ""
		}
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body)
	}
	serving := func() (stop func()) {
		running, cancel := context.WithCancel(ctx)
		ended := make(chan error, 1)
		go func() { ended <- run(running, []string{"serve"}, getenv, &safe{}) }()
		eventually(t, "the server answers", func() bool { status, _ := ready(); return status != 0 })
		return func() {
			cancel()
			if err := <-ended; err != nil {
				t.Error(err)
			}
		}
	}
	stop := serving()
	if status, body := ready(); status != 200 {
		t.Errorf("%d %s", status, body)
	}
	stop()
	if _, err := os.Stat(values["STORAGE_PATH"]); !os.IsNotExist(err) {
		t.Error("a folder was made although files are in the bucket")
	}
	values["S3_SECRET_ACCESS_KEY"] = "wrong"
	stop = serving()
	if status, body := ready(); status != 503 || !strings.Contains(body, "storage") || strings.Contains(body, "wrong") {
		t.Errorf("%d %s", status, body)
	}
	stop()
}
