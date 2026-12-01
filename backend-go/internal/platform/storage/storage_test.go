package storage

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestLocal(t *testing.T) {
	ctx := context.Background()
	store, err := NewLocal(t.TempDir() + "/uploads")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "avatar/abc-1.jpg", []byte("picture")); err != nil {
		t.Fatal(err)
	}
	file, err := store.Open(ctx, "avatar/abc-1.jpg")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(file)
	_ = file.Close()
	if string(data) != "picture" {
		t.Errorf("read %q", data)
	}
	for range 2 {
		if err := store.Delete(ctx, "avatar/abc-1.jpg"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Open(ctx, "avatar/abc-1.jpg"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	for _, key := range []string{"../etc/passwd", "avatar/../../x.jpg", "/etc/passwd.txt", "avatar/x", "avatar\\x.jpg", ""} {
		if err := store.Put(ctx, key, []byte("x")); err == nil {
			t.Errorf("Put accepted %q", key)
		}
		if _, err := store.Open(ctx, key); err == nil {
			t.Errorf("Open accepted %q", key)
		}
	}
}
