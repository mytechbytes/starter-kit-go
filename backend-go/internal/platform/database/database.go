// Package database holds the PostgreSQL pool and carries transactions through the context, so that services of
// different modules can take part in one transaction without knowing about each other.
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Conn is what a repository needs to run queries: the pool, or the transaction in progress.
type Conn interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// Transactor runs work that must happen entirely or not at all.
type Transactor interface {
	InTx(ctx context.Context, work func(context.Context) error) error
}

// DB is the application's connection to PostgreSQL.
type DB struct {
	Pool *pgxpool.Pool
}

// Option changes how the pool is made.
type Option func(*pgxpool.Config)

// Traced follows each query with tracer; a nil one changes nothing.
func Traced(tracer pgx.QueryTracer) Option {
	return func(c *pgxpool.Config) {
		if tracer != nil {
			c.ConnConfig.Tracer = tracer
		}
	}
}

// Open makes a pool. It does not wait for the server: readiness reports whether it can be reached.
func Open(ctx context.Context, url string, options ...Option) (*DB, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		// The parser's message can repeat the address, password included.
		return nil, errors.New("DATABASE_URL is not a PostgreSQL address")
	}
	config.MaxConnIdleTime = 5 * time.Minute
	for _, option := range options {
		option(config)
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	return &DB{Pool: pool}, nil
}

// Close waits for connections in use to be returned, then closes them.
func (d *DB) Close() { d.Pool.Close() }

// Ping reports whether the server answers.
func (d *DB) Ping(ctx context.Context) error { return d.Pool.Ping(ctx) }

type txKey struct{}

type transaction struct {
	tx          pgx.Tx
	afterCommit []func()
}

// Conn returns the transaction carried by ctx, or the pool.
func (d *DB) Conn(ctx context.Context) Conn {
	if t, ok := ctx.Value(txKey{}).(*transaction); ok {
		return t.tx
	}
	return d.Pool
}

// InTx runs work in a transaction, committed if work succeeds. A call inside another joins it.
func (d *DB) InTx(ctx context.Context, work func(context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*transaction); ok {
		return work(ctx)
	}
	t := &transaction{}
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		t.tx = tx
		return work(context.WithValue(ctx, txKey{}, t))
	})
	if err != nil {
		return err
	}
	for _, then := range t.afterCommit {
		then()
	}
	return nil
}

// AfterCommit runs then once the transaction carried by ctx has been committed, and not at all if it is undone. With no
// transaction it runs at once. For telling others about a change, which they must not hear of before it is real.
func AfterCommit(ctx context.Context, then func()) {
	if t, ok := ctx.Value(txKey{}).(*transaction); ok {
		t.afterCommit = append(t.afterCommit, then)
		return
	}
	then()
}

// IsUniqueViolation reports whether err is a breach of the named unique constraint or index.
func IsUniqueViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}
