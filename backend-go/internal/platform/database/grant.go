package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// GrantRuntime gives the account the application runs as what it needs and no more. It reads and writes rows; it cannot
// change tables or remove the safeguards on them, rewrite or empty the audit log, delete rows of a table whose comment
// begins "kept:", or say which migrations have run. The role must exist. url connects as the owner of the tables; run it
// after migrations, so that new tables are covered.
func GrantRuntime(ctx context.Context, url, role string) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		// The message can repeat the address, password included.
		return errors.New("could not connect to the database to grant rights")
	}
	defer func() { _ = conn.Close(ctx) }()

	var owner string
	if err := conn.QueryRow(ctx, `SELECT current_user`).Scan(&owner); err != nil {
		return err
	}
	if owner == role {
		return fmt.Errorf("%q owns the tables: the application's account must be another", role)
	}
	var powerful bool
	err = conn.QueryRow(ctx, `SELECT rolsuper OR pg_has_role(oid, $2, 'member') FROM pg_roles WHERE rolname = $1`, role, owner).Scan(&powerful)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("there is no database role %q: create it first", role)
	case err != nil:
		return err
	case powerful:
		return fmt.Errorf("%q is a superuser or acts as the owner, so rights cannot be withheld from it", role)
	}

	name := pgx.Identifier{role}.Sanitize()
	// In one transaction, so that the application never sees itself with more than it ends with.
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// Which tables to hold back is asked of the database itself, so that a module's are covered by its migrations
		// alone, and stay covered if the module is later taken out and its tables are left.
		histories, err := tables(ctx, tx, `c.relname::text = $1::text OR starts_with(c.relname::text, $1::text || '_')`, historyTable)
		if err != nil {
			return err
		}
		kept, err := tables(ctx, tx, `starts_with(obj_description(c.oid, 'pg_class'), $1)`, "kept:")
		if err != nil {
			return err
		}
		statements := []string{
			"GRANT USAGE ON SCHEMA public TO %s",
			"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO %s",
			"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO %s",
			"REVOKE UPDATE, DELETE ON audit_logs FROM %s",
		}
		for _, table := range kept {
			statements = append(statements, "REVOKE DELETE ON "+table+" FROM %s")
		}
		for _, table := range histories {
			statements = append(statements, "REVOKE INSERT, UPDATE, DELETE ON "+table+" FROM %s")
		}
		for _, statement := range statements {
			if _, err := tx.Exec(ctx, fmt.Sprintf(statement, name)); err != nil {
				return fmt.Errorf("grant rights to %q: %w", role, err)
			}
		}
		return nil
	})
}

// tables names the tables of the application's schema that meet a condition, ready to be put in a statement.
func tables(ctx context.Context, tx pgx.Tx, condition string, argument string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT c.relname::text FROM pg_class c
		WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p') AND (`+condition+`) ORDER BY 1`, argument)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for i, name := range names {
		names[i] = pgx.Identifier{name}.Sanitize()
	}
	return names, nil
}
