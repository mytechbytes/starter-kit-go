package app_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"starterkit/internal/installed"
	"starterkit/internal/testsupport"
)

// The record of what the migrations make: tables, columns, rules, indexes, triggers, functions, the application's
// rights and the rows that come with them. A change to any of it shows here, line by line, so that reorganising the
// migrations cannot quietly change what they make. After a change that is meant:
//
//	RECORD_DATABASE=1 go test ./internal/app -run TestTheDatabaseIsAsRecorded
//
// The record's first line names the modules it was made with. A program built without one of them makes less, so the
// test is skipped there.
const databaseRecord = "testdata/database.record"

// modulesRecorded begins the record's first line.
const modulesRecorded = "== modules:"

// The tables that say which migrations have run are the migrator's own, not part of what it makes.
const notHistory = ` NOT LIKE 'schema\_migrations%'`

func TestTheDatabaseIsAsRecorded(t *testing.T) {
	db, _ := testsupport.Database(t)
	ctx := context.Background()
	var out strings.Builder
	var built []string
	for _, source := range installed.Migrations() {
		if source.Name != "" {
			built = append(built, source.Name)
		}
	}
	out.WriteString(modulesRecorded + " " + strings.Join(built, " ") + "\n")

	section := func(title, query string, args ...any) {
		t.Helper()
		out.WriteString("== " + title + "\n")
		rows, err := db.Pool.Query(ctx, query, args...)
		if err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("%s: %v", title, err)
		}
		for _, line := range lines {
			out.WriteString(strings.TrimRight(line, "\n") + "\n")
		}
	}

	section("extensions", `SELECT extname::text FROM pg_extension ORDER BY 1`)
	// By name, not by place: the order of a table's columns is not part of what is promised.
	section("columns", `
		SELECT format('%s.%s %s(%s) null=%s default=%s', table_name, column_name, data_type, udt_name, is_nullable,
			coalesce(column_default, '-'))
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name`+notHistory+`
		ORDER BY table_name COLLATE "C", column_name COLLATE "C"`)
	section("constraints", `
		SELECT format('%s %s %s', c.relname, k.conname, pg_get_constraintdef(k.oid))
		FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid
		WHERE k.connamespace = 'public'::regnamespace AND c.relname`+notHistory+`
		ORDER BY c.relname COLLATE "C", k.conname COLLATE "C"`)
	section("indexes", `
		SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename`+notHistory+`
		ORDER BY tablename COLLATE "C", indexname COLLATE "C"`)
	section("triggers", `
		SELECT pg_get_triggerdef(g.oid) FROM pg_trigger g JOIN pg_class c ON c.oid = g.tgrelid
		WHERE NOT g.tgisinternal AND c.relnamespace = 'public'::regnamespace
		ORDER BY c.relname COLLATE "C", g.tgname COLLATE "C"`)
	section("functions", `
		SELECT pg_get_functiondef(p.oid) FROM pg_proc p
		WHERE p.pronamespace = 'public'::regnamespace AND p.prokind = 'f'
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
		ORDER BY p.proname COLLATE "C"`)
	section("sequences", `SELECT sequencename::text FROM pg_sequences WHERE schemaname = 'public' ORDER BY 1`)
	section("rights of the application", `
		SELECT format('%s %s', table_name, string_agg(privilege_type, ',' ORDER BY privilege_type))
		FROM information_schema.role_table_grants
		WHERE grantee = $1 AND table_schema = 'public' AND table_name`+notHistory+`
		GROUP BY table_name ORDER BY table_name COLLATE "C"`, testsupport.AppRole)

	rows, err := db.Pool.Query(ctx, `SELECT tablename::text FROM pg_tables
		WHERE schemaname = 'public' AND tablename`+notHistory+` ORDER BY tablename COLLATE "C"`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		// Times and the identifiers made up as rows are added differ from one database to the next.
		query := `SELECT (to_jsonb(t) - 'created_at' - 'updated_at')::text AS line FROM ` + pgx.Identifier{table}.Sanitize() + ` t`
		switch table {
		case "permissions":
			query = `SELECT (to_jsonb(t) - 'created_at' - 'updated_at' - 'id')::text AS line FROM permissions t`
		case "role_permissions":
			query = `SELECT format('%s may %s.%s.%s.%s', r.key, p.scope, p.module, p.resource, p.action) AS line
				FROM role_permissions g JOIN roles r ON r.id = g.role_id JOIN permissions p ON p.id = g.permission_id`
		}
		var count int
		if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count > 0 {
			section("rows of "+table, `SELECT line FROM (`+query+`) rows ORDER BY line COLLATE "C"`)
		}
	}

	if os.Getenv("RECORD_DATABASE") != "" {
		if err := os.WriteFile(databaseRecord, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	recorded, err := os.ReadFile(databaseRecord)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(recorded), "\n")
	for _, name := range strings.Fields(strings.TrimPrefix(first, modulesRecorded)) {
		if !slices.Contains(built, name) {
			t.Skip("the record was made with " + name + ", which this program is built without")
		}
	}
	if missing, added := difference(string(recorded), out.String()); len(missing)+len(added) > 0 {
		t.Errorf("the migrations no longer make what is recorded in %s\nrecorded, but not made:\n  %s\nmade, but not recorded:\n  %s",
			databaseRecord, strings.Join(missing, "\n  "), strings.Join(added, "\n  "))
	}
}

// difference lists the lines of one text that the other does not have, as often as it does not have them.
func difference(before, after string) (missing, added []string) {
	count := map[string]int{}
	for _, line := range strings.Split(before, "\n") {
		count[line]++
	}
	for _, line := range strings.Split(after, "\n") {
		count[line]--
	}
	for _, line := range strings.Split(before, "\n") {
		if count[line] > 0 {
			missing, count[line] = append(missing, line), count[line]-1
		}
	}
	for _, line := range strings.Split(after, "\n") {
		if count[line] < 0 {
			added, count[line] = append(added, line), count[line]+1
		}
	}
	return missing, added
}
