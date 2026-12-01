package app_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/app"
	"starterkit/internal/modules/notifications"
	notificationspg "starterkit/internal/modules/notifications/postgres"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/mail"
	"starterkit/internal/platform/storage"
	"starterkit/internal/testsupport"
)

const password = "sample-password-for-tests"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// world is a migrated database holding the sample accounts and teams, with the outside world replaced by what the
// tests can look into.
type world struct {
	// db connects as the owner of the tables, for tests to arrange and look; app as the application itself, which is
	// what the services use. address is the owner's.
	db      *database.DB
	app     *database.DB
	address string
	modules app.Modules
	infra   app.Infrastructure
	queue   *fakeQueue
	inbox   *inbox
	uploads string // the folder file storage keeps them in
}

type fakeQueue struct {
	mu   sync.Mutex
	ids  []uuid.UUID
	fail error
}

func (q *fakeQueue) Deliver(_ context.Context, id uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.fail != nil {
		return q.fail
	}
	q.ids = append(q.ids, id)
	return nil
}

func (q *fakeQueue) take() []uuid.UUID {
	q.mu.Lock()
	defer q.mu.Unlock()
	ids := q.ids
	q.ids = nil
	return ids
}

// inbox receives what would have been sent, by email or by text message.
type inbox struct {
	mu       sync.Mutex
	messages []mail.Message
	fail     error
}

func (i *inbox) deliver(m mail.Message) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.fail != nil {
		return i.fail
	}
	i.messages = append(i.messages, m)
	return nil
}

type mailer struct{ inbox *inbox }

func (m mailer) Send(_ context.Context, message mail.Message) error { return m.inbox.deliver(message) }

type texter struct{ inbox *inbox }

func (s texter) Send(_ context.Context, to, text string) error {
	return s.inbox.deliver(mail.Message{To: to, Text: text})
}

func testConfig() config.Config {
	return config.Config{
		Env: config.Test, AppOrigin: "http://app.test",
		AuthSecret: bytes.Repeat([]byte("a"), 32), EncryptionKey: bytes.Repeat([]byte{7}, 32),
		SMS: config.SMS{Provider: "mailpit", DefaultCountry: "IN"},
		// The test client stands where the proxy would, so that it can say which address it calls from.
		TrustedProxies: []string{"127.0.0.1/32", "::1/128"},
	}
}

func infrastructure(t *testing.T, db *database.DB) (world, app.Infrastructure) {
	t.Helper()
	w := world{db: db, queue: &fakeQueue{}, inbox: &inbox{}}
	w.infra = app.Infrastructure{
		Config: testConfig(), Logger: quiet, DB: db, Redis: testsupport.Redis(t), Queue: w.queue,
		Mail: mailer{w.inbox}, SMS: texter{w.inbox},
	}
	w.uploads = t.TempDir()
	uploads, err := storage.NewLocal(w.uploads)
	if err != nil {
		t.Fatal(err)
	}
	w.infra.Storage = uploads
	return w, w.infra
}

// build makes the services again, after a change to what they stand on.
func (w *world) build(t *testing.T) {
	t.Helper()
	modules, err := app.NewModules(w.infra)
	if err != nil {
		t.Fatal(err)
	}
	w.modules = modules
}

// unseeded is a migrated database with the services on it.
func unseeded(t *testing.T) world {
	t.Helper()
	db, address := testsupport.Database(t)
	w, _ := infrastructure(t, db)
	w.address, w.app = address, testsupport.AsApplication(t, address)
	w.infra.DB = w.app
	w.build(t)
	return w
}

func seeded(t *testing.T) world {
	t.Helper()
	w := unseeded(t)
	if _, err := app.Seed(context.Background(), w.app, w.modules, password); err != nil {
		t.Fatal(err)
	}
	return w
}

// sent runs the worker over what is queued and returns the messages it sent, forgetting them.
func (w world) sent(t *testing.T) []mail.Message {
	t.Helper()
	for _, id := range w.queue.take() {
		if err := w.modules.Dispatcher.Deliver(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	w.inbox.mu.Lock()
	defer w.inbox.mu.Unlock()
	messages := w.inbox.messages
	w.inbox.messages = nil
	return messages
}

// id returns the single value a query finds.
func (w world) id(t *testing.T, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := w.db.Pool.QueryRow(context.Background(), query, args...).Scan(&id); err != nil {
		t.Fatalf("%s %v: %v", query, args, err)
	}
	return id
}

func (w world) user(t *testing.T, email string) uuid.UUID {
	return w.id(t, `SELECT id FROM users WHERE email = $1`, email)
}

func (w world) team(t *testing.T, name string) uuid.UUID {
	return w.id(t, `SELECT id FROM teams WHERE name = $1`, name)
}

func (w world) role(t *testing.T, key string) uuid.UUID {
	return w.id(t, `SELECT id FROM roles WHERE key = $1`, key)
}

func (w world) exec(t *testing.T, statement string, args ...any) {
	t.Helper()
	if _, err := w.db.Pool.Exec(context.Background(), statement, args...); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func (w world) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := w.db.Pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func seedAgain(w world) ([]string, error) {
	return app.Seed(context.Background(), w.app, w.modules, password)
}

func mustAddr(s string) netip.Addr { return netip.MustParseAddr(s) }

// routerFor builds the routes, logging to logger if one is given.
func routerFor(t *testing.T, cfg config.Config, modules app.Modules, logger ...*slog.Logger) http.Handler {
	t.Helper()
	log := quiet
	if len(logger) > 0 && logger[0] != nil {
		log = logger[0]
	}
	r, err := app.NewRouter(app.RouterOptions{Config: cfg, Logger: log, Modules: modules, StreamHeartbeat: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// outbox is an Outbox on the world's database and queue, with the key its dispatcher reads with.
func (w world) outbox(t *testing.T) *notifications.Outbox {
	t.Helper()
	deliveries := notificationspg.NewRepository(w.db)
	templates := notifications.Templates{Repository: notificationspg.Templates{Repository: deliveries}, Logger: quiet}
	return notifications.NewOutbox(deliveries, w.queue, w.modules.Dispatcher.Box, w.modules.Settings, templates, w.modules.Editor.Languages, quiet)
}
