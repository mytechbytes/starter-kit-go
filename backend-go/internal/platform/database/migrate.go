package database

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the pgx5 scheme
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// historyTable keeps which of the core's migrations have run; a module's is named after it, behind this one's name.
const historyTable = "schema_migrations"

// Source is one set of migrations, with a history of its own: the core's, which has no name, or a module's.
type Source struct {
	Name  string
	Files fs.FS
}

func (s Source) table() string {
	if s.Name == "" {
		return historyTable
	}
	return historyTable + "_" + s.Name
}

func (s Source) label() string {
	if s.Name == "" {
		return "database"
	}
	return s.Name
}

// Migrator changes the database's shape using the migrations built into the program. The sets are applied in the order
// given, the core's first, and undone in the opposite order.
type Migrator struct {
	parts []part
}

type part struct {
	Source
	m *migrate.Migrate
}

// Standing is where one set of migrations is. Version is 0 where none has been applied; Dirty means one failed part of
// the way.
type Standing struct {
	Name    string
	Version uint
	Dirty   bool
}

// NewMigrator connects to address and reads the migrations of each set.
func NewMigrator(address string, sources ...Source) (*Migrator, error) {
	if !strings.Contains(address, "://") {
		return nil, errors.New("DATABASE_URL must start with postgres://")
	}
	parsed, err := url.Parse(address)
	if err != nil {
		// The message can repeat the address, password included.
		return nil, errors.New("DATABASE_URL cannot be read")
	}
	parsed.Scheme = "pgx5"
	g := &Migrator{}
	for _, s := range sources {
		files, err := iofs.New(s.Files, ".")
		if err != nil {
			return nil, errors.Join(fmt.Errorf("read %s migrations: %w", s.label(), err), g.Close())
		}
		to := *parsed
		query := to.Query()
		query.Set("x-migrations-table", s.table())
		to.RawQuery = query.Encode()
		m, err := migrate.NewWithSourceInstance("iofs", files, to.String())
		if err != nil {
			return nil, errors.Join(fmt.Errorf("connect for migration: %w", err), g.Close())
		}
		g.parts = append(g.parts, part{s, m})
	}
	return g, nil
}

// Up applies every migration not yet applied.
func (g *Migrator) Up() error {
	for _, p := range g.parts {
		if err := unchanged(p.m.Up()); err != nil {
			return fmt.Errorf("%s: %w", p.label(), err)
		}
	}
	return nil
}

// Down undoes the newest steps migrations of one set: the core's where name is empty.
func (g *Migrator) Down(name string, steps int) error {
	if steps <= 0 {
		return errors.New("the number of migrations to undo must be positive")
	}
	for _, p := range g.parts {
		if p.Name == name {
			return unchanged(p.m.Steps(-steps))
		}
	}
	return fmt.Errorf("there is no module %q with migrations", name)
}

// DownAll undoes every migration, removing all data.
func (g *Migrator) DownAll() error {
	for i := len(g.parts) - 1; i >= 0; i-- {
		if err := unchanged(g.parts[i].m.Down()); err != nil {
			return fmt.Errorf("%s: %w", g.parts[i].label(), err)
		}
	}
	return nil
}

// Standings are where each set is, in the order they are applied.
func (g *Migrator) Standings() ([]Standing, error) {
	var out []Standing
	for _, p := range g.parts {
		version, dirty, err := p.m.Version()
		if errors.Is(err, migrate.ErrNilVersion) {
			version, dirty, err = 0, false, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.label(), err)
		}
		out = append(out, Standing{p.Name, version, dirty})
	}
	return out, nil
}

// Close releases the connections.
func (g *Migrator) Close() error {
	var failed []error
	for _, p := range g.parts {
		sourceErr, databaseErr := p.m.Close()
		failed = append(failed, sourceErr, databaseErr)
	}
	return errors.Join(failed...)
}

func unchanged(err error) error {
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}

// LatestVersion is the newest migration in files.
func LatestVersion(files fs.FS) (uint, error) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return 0, err
	}
	var latest uint
	for _, entry := range entries {
		if m, err := source.DefaultParse(entry.Name()); err == nil && m.Version > latest {
			latest = m.Version
		}
	}
	if latest == 0 {
		return 0, errors.New("there are no migrations")
	}
	return latest, nil
}

// SchemaCheck reads what each set of migrations asks for, and returns a check that the database has it all, cleanly
// applied. A newer database is accepted, so that old instances stay ready while a new release rolls out.
func (d *DB) SchemaCheck(sources ...Source) (func(context.Context) error, error) {
	type wanted struct {
		Source
		version uint
	}
	var all []wanted
	for _, s := range sources {
		latest, err := LatestVersion(s.Files)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.label(), err)
		}
		all = append(all, wanted{s, latest})
	}
	return func(ctx context.Context) error {
		for _, w := range all {
			if err := d.checkVersion(ctx, w.Source, w.version); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

func (d *DB) checkVersion(ctx context.Context, s Source, wanted uint) error {
	var version int64
	var dirty bool
	err := d.Pool.QueryRow(ctx, `SELECT version, dirty FROM `+pgx.Identifier{s.table()}.Sanitize()+` LIMIT 1`).
		Scan(&version, &dirty)
	var refusal *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &refusal) && refusal.Code == "42P01": // no such table
		return fmt.Errorf("%s: no migration has been applied", s.label())
	case err != nil:
		return err
	case dirty:
		return fmt.Errorf("%s: migration %d failed part of the way", s.label(), version)
	case version < int64(wanted):
		return fmt.Errorf("%s is at migration %d, this program needs %d", s.label(), version, wanted)
	}
	return nil
}
