package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"starterkit/internal/modules/files"
	filespg "starterkit/internal/modules/files/postgres"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/storage"
)

const moveUsage = "usage: server copy-files to-bucket|to-folder"

// copyFiles brings the files from the folder (STORAGE_PATH) into the bucket the S3_ variables name, or back. Which of
// the two the application is using does not matter: nothing is removed from either.
func copyFiles(ctx context.Context, cfg config.Config, args []string, out io.Writer) error {
	if len(args) != 1 || (args[0] != "to-bucket" && args[0] != "to-folder") {
		return errors.New(moveUsage)
	}
	if cfg.S3 == nil {
		return errors.New("set the S3_ variables to the bucket the files are copied to or from")
	}
	folder, err := storage.NewLocal(cfg.StoragePath)
	if err != nil {
		return err
	}
	bucket, err := storage.NewS3(*cfg.S3)
	if err != nil {
		return err
	}
	if err := bucket.Check(ctx); err != nil {
		return fmt.Errorf("the bucket cannot be used: %w", err)
	}
	var from, to storage.Store = folder, bucket
	if args[0] == "to-folder" {
		from, to = bucket, folder
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	service := &files.Service{Repository: filespg.NewRepository(db)}
	done, err := service.Copy(ctx, from, to)
	if _, werr := fmt.Fprintf(out, "copied %d, already there %d, missing %d\n", done.Copied, done.Already, len(done.Missing)); werr != nil {
		return werr
	}
	for _, key := range done.Missing {
		if _, werr := fmt.Fprintf(out, "missing: %s\n", key); werr != nil {
			return werr
		}
	}
	if err != nil {
		return err
	}
	if len(done.Missing) > 0 {
		return fmt.Errorf("%d files are in neither place", len(done.Missing))
	}
	return nil
}
