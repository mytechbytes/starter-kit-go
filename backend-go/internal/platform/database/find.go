package database

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Find reads the first rows that hold the words, for a search. What begins with them comes first, then the rest, each
// by name. query, name and every column are expressions of the query's rows, written in the program; words and the
// values of w are sent apart from them.
func Find[T any](ctx context.Context, db *DB, query string, w *Where, words, name string, most int,
	scan func(pgx.CollectableRow) (T, error), columns ...string) ([]T, error) {
	w.Search(words, columns...)
	begins := w.Value(strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(words) + "%")
	text := query + w.String() + " ORDER BY (" + name + " ILIKE " + begins + ") DESC, lower(" + name + "), id LIMIT " + w.Value(most)
	rows, err := db.Conn(ctx).Query(ctx, text, w.Values()...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}
