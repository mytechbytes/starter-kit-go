// Package testsupport gives tests a real PostgreSQL and Redis in containers. Each test gets an empty or freshly
// migrated database of its own, so tests cannot see each other's data.
package testsupport

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"starterkit/internal/installed"
	"starterkit/internal/platform/database"
)

// The images Compose runs as well.
const (
	postgresImage = "postgres:18-alpine"
	redisImage    = "redis:8-alpine"
)

const template = "migrated_template"

// AppRole is the database account the application runs as in its tests: it has only the rights it has in production,
// so that a change needing more fails here and not there.
const AppRole = "app_runtime"

// Containers are started once for each test package and removed by Testcontainers when it ends.
var (
	postgresOnce = sync.OnceValues(startPostgres)
	redisOnce    = sync.OnceValues(startRedis)
	counter      atomic.Int64
	creating     sync.Mutex
)

func startPostgres() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	container, err := postgres.Run(ctx, postgresImage,
		postgres.WithDatabase("app"), postgres.WithUsername("app"), postgres.WithPassword("test-only"),
		postgres.BasicWaitStrategies())
	if err != nil {
		return "", fmt.Errorf("start postgres: %w", err)
	}
	address, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return "", err
	}
	if err := create(ctx, address, template, ""); err != nil {
		return "", err
	}
	if err := migrate(withDatabase(address, template)); err != nil {
		return "", err
	}
	// Rights are part of a database, so every copy of the template has them.
	if err := execute(ctx, address, "CREATE ROLE "+AppRole+" LOGIN PASSWORD 'test-only'"); err != nil {
		return "", err
	}
	if err := database.GrantRuntime(ctx, withDatabase(address, template), AppRole); err != nil {
		return "", err
	}
	return address, nil
}

func startRedis() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	container, err := tcredis.Run(ctx, redisImage)
	if err != nil {
		return "", fmt.Errorf("start redis: %w", err)
	}
	return container.ConnectionString(ctx)
}

func migrate(address string) error {
	migrator, err := database.NewMigrator(address, installed.Migrations()...)
	if err != nil {
		return err
	}
	if err := migrator.Up(); err != nil {
		return err
	}
	return migrator.Close()
}

func withDatabase(address, name string) string {
	u, err := url.Parse(address)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + name
	return u.String()
}

func create(ctx context.Context, address, name, from string) error {
	conn, err := pgx.Connect(ctx, address)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	statement := "CREATE DATABASE " + pgx.Identifier{name}.Sanitize()
	if from != "" {
		statement += " TEMPLATE " + pgx.Identifier{from}.Sanitize()
	}
	_, err = conn.Exec(ctx, statement)
	return err
}

func newDatabase(t *testing.T, from string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs containers; run without -short")
	}
	address, err := postgresOnce()
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("test_%d", counter.Add(1))
	creating.Lock() // PostgreSQL copies a template for one caller at a time
	defer creating.Unlock()
	if err := create(context.Background(), address, name, from); err != nil {
		t.Fatal(err)
	}
	return withDatabase(address, name)
}

func execute(ctx context.Context, address, statement string) error {
	conn, err := pgx.Connect(ctx, address)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, statement)
	return err
}

// AsApplication connects to a database made by Database as the application does, with its rights and no more.
func AsApplication(t *testing.T, address string) *database.DB {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(AppRole, "test-only")
	db, err := database.Open(context.Background(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// EmptyDatabaseURL is the address of a database with nothing in it.
func EmptyDatabaseURL(t *testing.T) string { return newDatabase(t, "") }

// Database is a migrated database of this test's own, and its address.
func Database(t *testing.T) (*database.DB, string) {
	t.Helper()
	address := newDatabase(t, template)
	db, err := database.Open(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db, address
}

// Redis is a client of an emptied Redis server. Tests of one package must not use it at the same time.
func Redis(t *testing.T) *redis.Client {
	t.Helper()
	options, err := redis.ParseURL(RedisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })
	if err := client.FlushDB(context.Background()).Err(); err != nil {
		t.Fatal(err)
	}
	return client
}

// RedisURL is the address of a Redis server.
func RedisURL(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs containers; run without -short")
	}
	address, err := redisOnce()
	if err != nil {
		t.Fatal(err)
	}
	return address
}
