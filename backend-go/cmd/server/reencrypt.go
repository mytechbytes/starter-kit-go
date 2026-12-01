package main

import (
	"context"
	"fmt"
	"io"

	"starterkit/internal/installed"
	"starterkit/internal/modules/notifications"
	notificationspg "starterkit/internal/modules/notifications/postgres"
	"starterkit/internal/modules/security"
	securitypg "starterkit/internal/modules/security/postgres"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/secrets"
)

// reencrypt puts everything stored encrypted under ENCRYPTION_KEY, opening what is under one of
// ENCRYPTION_OTHER_KEYS. Run it once every server and worker has the new key; then the old one can go.
func reencrypt(ctx context.Context, cfg config.Config, out io.Writer) error {
	box, err := secrets.NewBox(cfg.EncryptionKey, cfg.OtherKeys...)
	if err != nil {
		return err
	}
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	deliveries := notificationspg.NewRepository(db)
	kinds := []struct {
		name   string
		reseal func(context.Context) (secrets.Resealed, error)
	}{
		{"authenticator secrets", (&security.Factors{Repository: securitypg.NewRepository(db), Box: box}).Reseal},
		{"waiting messages", notifications.Dispatcher{Repository: deliveries, Box: box}.Reseal},
		{"browser subscriptions", (&notifications.Devices{Store: notificationspg.Browsers{Repository: deliveries}, Box: box}).Reseal},
	}
	for _, m := range installed.Modules() {
		if m.Reencrypt == nil {
			continue
		}
		for _, its := range m.Reencrypt(db, box) {
			kinds = append(kinds, struct {
				name   string
				reseal func(context.Context) (secrets.Resealed, error)
			}{its.Name, its.Reseal})
		}
	}
	unreadable := 0
	for _, kind := range kinds {
		done, err := kind.reseal(ctx)
		if _, werr := fmt.Fprintf(out, "%s: %d moved to the current key, %d already under it, %d unreadable\n",
			kind.name, done.Moved, done.Current, len(done.Unreadable)); werr != nil {
			return werr
		}
		for _, id := range done.Unreadable {
			if _, werr := fmt.Fprintf(out, "unreadable: %s of record %s\n", kind.name, id); werr != nil {
				return werr
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", kind.name, err)
		}
		unreadable += len(done.Unreadable)
	}
	if unreadable > 0 {
		return fmt.Errorf("%d values open with none of the keys: add the key they were stored under to ENCRYPTION_OTHER_KEYS", unreadable)
	}
	return nil
}
