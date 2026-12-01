package files

// Moving every file from one store to another, as when an installation leaves a disk for object storage.

import (
	"context"
	"errors"
	"fmt"
	"io"

	"starterkit/internal/platform/storage"
)

// Stored is where one file's bytes are, and how many there should be.
type Stored struct {
	Key  string
	Size int64
}

// Copied counts what a copy did.
type Copied struct {
	// Copied were written now; Already were there, whole, before.
	Copied, Already int
	// Missing are the keys of files that are in neither store.
	Missing []string
}

const copyPage = 500

// Copy puts every file the application knows of from one store into another, and changes nothing else: the first store
// keeps its files. A file already whole in the second is left alone, so it can be run again, as after an interruption
// or to bring over what arrived meanwhile. It stops at the first fault of either store.
func (s *Service) Copy(ctx context.Context, from, to storage.Store) (Copied, error) {
	var done Copied
	after := ""
	for {
		page, err := s.Repository.Stored(ctx, after, copyPage)
		if err != nil {
			return done, err
		}
		for _, file := range page {
			after = file.Key
			if err := copyOne(ctx, from, to, file, &done); err != nil {
				return done, fmt.Errorf("copy %s: %w", file.Key, err)
			}
		}
		if len(page) < copyPage {
			return done, nil
		}
	}
}

func copyOne(ctx context.Context, from, to storage.Store, file Stored, done *Copied) error {
	switch size, err := to.Size(ctx, file.Key); {
	case err == nil && size == file.Size:
		done.Already++
		return nil
	case err != nil && !errors.Is(err, storage.ErrNotFound):
		return err
	}
	source, err := from.Open(ctx, file.Key)
	if errors.Is(err, storage.ErrNotFound) {
		done.Missing = append(done.Missing, file.Key)
		return nil
	}
	if err != nil {
		return err
	}
	data, err := io.ReadAll(source)
	if err := errors.Join(err, source.Close()); err != nil {
		return err
	}
	// What the application recorded is the measure: a file cut short is not passed on as whole.
	if int64(len(data)) != file.Size {
		return fmt.Errorf("it holds %d bytes, and %d were stored", len(data), file.Size)
	}
	if err := to.Put(ctx, file.Key, data); err != nil {
		return err
	}
	size, err := to.Size(ctx, file.Key)
	if err != nil {
		return err
	}
	if size != file.Size {
		return fmt.Errorf("the copy holds %d bytes of %d", size, file.Size)
	}
	done.Copied++
	return nil
}
