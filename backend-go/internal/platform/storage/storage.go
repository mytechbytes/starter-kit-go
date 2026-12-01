// Package storage keeps uploaded files. Store is what the application knows; Local keeps them on a disk and S3 in a
// bucket of S3-compatible object storage. Several server instances need a bucket, or a disk they share.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// ErrNotFound means there is no file under the key.
var ErrNotFound = errors.New("no such file")

// Store keeps files by key.
type Store interface {
	Put(ctx context.Context, key string, data []byte) error
	// Open returns ErrNotFound for a key with nothing under it.
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	// Delete succeeds if there is nothing to delete.
	Delete(ctx context.Context, key string) error
	// Size returns how many bytes are under a key, or ErrNotFound.
	Size(ctx context.Context, key string) (int64, error)
	// Check reports whether the store can be used, for readiness.
	Check(ctx context.Context) error
}

// keys are made by the application, such as "avatar/0199….jpg"; nothing that could leave the folder is accepted.
var keyForm = regexp.MustCompile(`^[a-z_]+/[a-z0-9-]+\.[a-z]+$`)

// Local keeps files in a folder.
type Local struct{ dir string }

// NewLocal uses dir, making it if needed.
func NewLocal(dir string) (*Local, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("file storage: %w", err)
	}
	if err := os.MkdirAll(absolute, 0o750); err != nil {
		return nil, fmt.Errorf("file storage: %w", err)
	}
	return &Local{dir: absolute}, nil
}

func (l *Local) path(key string) (string, error) {
	if !keyForm.MatchString(key) {
		return "", fmt.Errorf("%q is not a storage key", key)
	}
	return filepath.Join(l.dir, filepath.FromSlash(key)), nil
}

// Put implements Store. A file appears whole or not at all.
func (l *Local) Put(_ context.Context, key string, data []byte) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(temporary.Name()) }() // nothing to remove once renamed
	_, writeErr := temporary.Write(data)
	if err := errors.Join(writeErr, temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// Open implements Store.
func (l *Local) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	path, err := l.path(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return file, err
}

// Delete implements Store.
func (l *Local) Delete(_ context.Context, key string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Size implements Store.
func (l *Local) Size(_ context.Context, key string) (int64, error) {
	path, err := l.path(key)
	if err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// Check implements Store: files can be written.
func (l *Local) Check(context.Context) error {
	file, err := os.CreateTemp(l.dir, ".ready-*")
	if err != nil {
		return err
	}
	return errors.Join(file.Close(), os.Remove(file.Name()))
}
