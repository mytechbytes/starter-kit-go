package database

// Lists whose order and filters vary with the request are written in Go rather than generated. Every value goes as a
// parameter, and every name that goes into the text comes from a table in the program.

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Where collects the conditions of a list and their values.
type Where struct {
	conditions []string
	values     []any
}

// Value adds a value and returns its place in the text, such as "$2".
func (w *Where) Value(v any) string {
	w.values = append(w.values, v)
	return "$" + strconv.Itoa(len(w.values))
}

// Add adds a condition, which every row must meet.
func (w *Where) Add(condition string) { w.conditions = append(w.conditions, condition) }

// Search keeps the rows in which one of the columns holds the words as typed: characters that mean something to LIKE
// are taken literally. Empty words keep every row.
func (w *Where) Search(text string, columns ...string) {
	if text == "" {
		return
	}
	pattern := w.Value("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%")
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = column + " ILIKE " + pattern
	}
	w.Add("(" + strings.Join(parts, " OR ") + ")")
}

// Values are what was added, in the order of their places.
func (w *Where) Values() []any { return w.values }

// String is the WHERE clause, or nothing.
func (w *Where) String() string {
	if len(w.conditions) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conditions, " AND ")
}

// Paging says which page of a list, and in what order.
type Paging struct {
	// Sort is a name the caller gave; one that is not in the table orders as "" does.
	Sort          string
	Descending    bool
	Limit, Offset int
}

// QueryPage reads one page of rows and how many there are in all. The query ends before WHERE and gives each row an
// "id", which settles the order of equals. sorts maps the names a caller may ask for to expressions.
func QueryPage[T any](ctx context.Context, conn Conn, query string, w *Where, sorts map[string]string, p Paging,
	scan func(pgx.CollectableRow) (T, error)) ([]T, int, error) {
	var total int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM ("+query+w.String()+") AS counted", w.values...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, ok := sorts[p.Sort]
	if !ok {
		order = sorts[""]
	}
	direction := ""
	if p.Descending {
		direction = " DESC"
	}
	text := query + w.String() + " ORDER BY " + order + direction + " NULLS LAST, id" + direction +
		" LIMIT " + w.Value(p.Limit) + " OFFSET " + w.Value(p.Offset)
	rows, err := conn.Query(ctx, text, w.values...)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, scan)
	return out, total, err
}
