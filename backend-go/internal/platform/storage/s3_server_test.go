package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"starterkit/internal/platform/storage"
	"starterkit/internal/testsupport"
)

// Against a real server that speaks the protocol and refuses a wrong signature.
func TestS3AgainstAServer(t *testing.T) {
	ctx := context.Background()
	for name, prefix := range map[string]string{"plain": "", "under a prefix": "live site/v1.0_~/"} {
		t.Run(name, func(t *testing.T) {
			options := testsupport.ObjectStorage(t, prefix)
			store, err := storage.NewS3(options)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Check(ctx); err != nil {
				t.Fatal(err)
			}
			const key = "avatar/0199-abc.jpg"
			if _, err := store.Open(ctx, key); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("before: %v", err)
			}
			if _, err := store.Size(ctx, key); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("size before: %v", err)
			}
			picture := bytes.Repeat([]byte{0, 1, 2, 250, 255}, 1<<20) // 5 MB, the largest accepted
			for _, data := range [][]byte{[]byte("first"), {}, picture} {
				if err := store.Put(ctx, key, data); err != nil {
					t.Fatal(err)
				}
				if size, err := store.Size(ctx, key); err != nil || size != int64(len(data)) {
					t.Fatalf("size %d %v, want %d", size, err, len(data))
				}
				file, err := store.Open(ctx, key)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(file)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatalf("read %d bytes, want %d: %v", len(got), len(data), err)
				}
				// What serving a file does to learn its length.
				if end, err := file.Seek(0, io.SeekEnd); err != nil || end != int64(len(data)) {
					t.Fatalf("seek %d %v", end, err)
				}
				_ = file.Close()
			}
			for range 2 {
				if err := store.Delete(ctx, key); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.Open(ctx, key); !errors.Is(err, storage.ErrNotFound) {
				t.Fatalf("after: %v", err)
			}
		})
	}

	good := testsupport.ObjectStorage(t, "")
	for name, change := range map[string]func(*storage.S3Options){
		"a wrong secret": func(o *storage.S3Options) { o.SecretKey = "not-it" },
		"an unknown key": func(o *storage.S3Options) { o.AccessKey = "nobody" },
		"no such bucket": func(o *storage.S3Options) { o.Bucket = "elsewhere" },
	} {
		options := good
		change(&options)
		store, err := storage.NewS3(options)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Check(ctx); err == nil || strings.Contains(err.Error(), good.SecretKey) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := store.Open(ctx, "avatar/a.jpg"); err == nil || errors.Is(err, storage.ErrNotFound) {
			t.Errorf("%s is taken for a missing file: %v", name, err)
		}
	}
}
