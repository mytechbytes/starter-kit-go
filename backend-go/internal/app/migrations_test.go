package app_test

import (
	"context"
	"testing"

	"starterkit/internal/installed"
	"starterkit/internal/platform/database"
	"starterkit/internal/testsupport"
)

func TestMigrationsFromCleanDatabaseAndBack(t *testing.T) {
	ctx := context.Background()
	address := testsupport.EmptyDatabaseURL(t)
	db, err := database.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sources := installed.Migrations()
	check, err := db.SchemaCheck(sources...)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(ctx); err == nil {
		t.Fatal("an empty database passed the schema check")
	}

	migrator, err := database.NewMigrator(address, sources...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrator.Close() }()

	// Up, all the way down, and up again: each down file must undo its up file completely.
	for round := 1; round <= 2; round++ {
		if err := migrator.Up(); err != nil {
			t.Fatalf("round %d up: %v", round, err)
		}
		if err := migrator.Up(); err != nil {
			t.Fatalf("a second up must do nothing: %v", err)
		}
		standings, err := migrator.Standings()
		if err != nil {
			t.Fatal(err)
		}
		for i, s := range standings {
			latest, err := database.LatestVersion(sources[i].Files)
			if err != nil || s.Dirty || s.Version != latest {
				t.Fatalf("round %d: %q at version %d dirty %t err %v, want %d", round, s.Name, s.Version, s.Dirty, err, latest)
			}
		}
		if err := check(ctx); err != nil {
			t.Fatal(err)
		}
		// A database behind the program, in one module, does not pass.
		if len(sources) > 1 {
			if err := migrator.Down(sources[1].Name, 1); err != nil {
				t.Fatal(err)
			}
			if err := check(ctx); err == nil {
				t.Fatal("a database behind the program passed the schema check")
			}
		}
		if err := migrator.Up(); err != nil {
			t.Fatal(err)
		}
		if round == 2 {
			break
		}
		// One step at a time, the last set first, so that a faulty down file is named.
		for i := len(sources) - 1; i >= 0; i-- {
			name := sources[i].Name
			for {
				now, err := migrator.Standings()
				if err != nil {
					t.Fatal(err)
				}
				if now[i].Version == 0 {
					break
				}
				if err := migrator.Down(name, 1); err != nil {
					t.Fatalf("undo %q migration %d: %v", name, now[i].Version, err)
				}
			}
		}
		var left int
		err = db.Pool.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename NOT LIKE 'schema\_migrations%')
			     + (SELECT count(*) FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace)`).Scan(&left)
		if err != nil || left != 0 {
			t.Fatalf("%d tables or functions are left after undoing everything (%v)", left, err)
		}
	}
	if err := migrator.Down("nothing", 1); err == nil {
		t.Error("undid migrations of a module that is not there")
	}
}

// An installation upgraded from before languages and deleted-account handling keeps its data, brought into line.
func TestUpgradingKeepsWhatIsThere(t *testing.T) {
	ctx := context.Background()
	address := testsupport.EmptyDatabaseURL(t)
	db, err := database.Open(ctx, address)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The core alone: what is upgraded here is its own.
	migrator, err := database.NewMigrator(address, installed.Migrations()[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrator.Close() }()
	const before = 12
	if err := migrator.Up(); err != nil {
		t.Fatal(err)
	}
	for {
		now, err := migrator.Standings()
		if err != nil {
			t.Fatal(err)
		}
		if now[0].Version <= before {
			break
		}
		if err := migrator.Down("", 1); err != nil {
			t.Fatal(err)
		}
	}
	// A person reading French, one erased, and one an administrator deleted, as they were then kept.
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO users (id, email, status, deleted_at) VALUES
			('00000000-0000-7000-8000-0000000000a1', 'reader@example.com', 'active', NULL),
			('00000000-0000-7000-8000-0000000000a2', NULL, 'deactivated', now()),
			('00000000-0000-7000-8000-0000000000a3', 'deleted@example.com', 'active', now());
		INSERT INTO user_profiles (user_id, display_name, language) VALUES
			('00000000-0000-7000-8000-0000000000a1', 'Reader', 'fr'),
			('00000000-0000-7000-8000-0000000000a2', 'Deleted user', 'en'),
			('00000000-0000-7000-8000-0000000000a3', 'Dee Leted', 'hi')`); err != nil {
		t.Fatal(err)
	}
	if err := migrator.Up(); err != nil {
		t.Fatal(err)
	}
	var languages, erased string
	if err := db.Pool.QueryRow(ctx, `SELECT string_agg(p.language, ',' ORDER BY u.id),
		string_agg((u.erased_at IS NOT NULL)::text, ',' ORDER BY u.id)
		FROM users u JOIN user_profiles p ON p.user_id = u.id`).Scan(&languages, &erased); err != nil {
		t.Fatal(err)
	}
	if languages != "en,en,hi" || erased != "false,true,false" {
		t.Errorf("languages %s, erased %s", languages, erased)
	}
}
