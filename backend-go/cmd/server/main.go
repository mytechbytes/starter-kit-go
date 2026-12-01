// Command server runs the application.
//
//	server serve                 answer requests (the default)
//	server worker                send queued messages
//	server migrate up            bring the database up to date, and give DATABASE_APP_ROLE, if set, its rights
//	server migrate down N|all    undo migrations; "all" removes every table and is refused in production
//	server migrate version       show where the database is
//	server seed                  add sample accounts (never in production); needs SEED_PASSWORD
//	server administrator EMAIL [NAME]
//	                             give someone every permission: the first administrator, or the way back in
//	server healthcheck           ask the running server whether it is alive, for containers
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // time zones, wherever the program runs

	"github.com/google/uuid"
	"starterkit/internal/app"
	"starterkit/internal/installed"

	"starterkit/internal/modules/admin"
	"starterkit/internal/modules/auth/providers"
	"starterkit/internal/platform/cache"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/health"
	"starterkit/internal/platform/logger"
	"starterkit/internal/platform/mail"
	"starterkit/internal/platform/push"
	"starterkit/internal/platform/queue"
	"starterkit/internal/platform/sms"
	"starterkit/internal/platform/storage"
)

const usage = "usage: server [serve | worker | migrate up|down N [MODULE]|down all|version | seed | administrator EMAIL [NAME] | copy-files to-bucket|to-folder | reencrypt | healthcheck | push-key]"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer) error {
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	// Asked from inside the container, where only the address to ask is needed.
	if command == "healthcheck" {
		return healthcheck(ctx, getenv("HTTP_ADDR"))
	}
	// Needs no settings: it is run to make one.
	if command == "push-key" {
		return pushKey(out)
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	watched, closeWatch, err := watch(ctx, command, cfg, logger.New(out, cfg.LogLevel))
	if err != nil {
		return err
	}
	defer closeWatch()
	log := watched.log
	// A crash is logged, and so reported, before the process ends.
	defer crash(log, closeWatch)

	switch command {
	case "serve":
		return serve(ctx, cfg, watched)
	case "worker":
		return work(ctx, cfg, watched)
	case "migrate":
		return migrate(ctx, cfg, args, getenv("DATABASE_APP_ROLE"), out)
	case "administrator":
		return appoint(ctx, cfg, log, args, out)
	case "reencrypt":
		if len(args) != 0 {
			return errors.New(usage)
		}
		return reencrypt(ctx, cfg, out)
	case "copy-files":
		return copyFiles(ctx, cfg, args, out)
	case "seed":
		return seed(ctx, cfg, log, getenv("SEED_PASSWORD"), out)
	}
	return fmt.Errorf("unknown command %q\n%s", command, usage)
}

// fileStore is where uploaded files are kept.
func fileStore(cfg config.Config) (storage.Store, error) {
	if cfg.S3Files {
		return storage.NewS3(*cfg.S3)
	}
	return storage.NewLocal(cfg.StoragePath)
}

// open connects to everything the application stands on. close releases it.
func open(ctx context.Context, cfg config.Config, log *slog.Logger, traced ...database.Option) (in app.Infrastructure, close func(), err error) {
	var closers []func()
	close = func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	defer func() {
		if err != nil {
			close()
		}
	}()
	db, err := database.Open(ctx, cfg.DatabaseURL, traced...)
	if err != nil {
		return in, close, err
	}
	closers = append(closers, db.Close)
	redis, err := cache.Open(cfg.RedisURL)
	if err != nil {
		return in, close, err
	}
	closers = append(closers, func() { _ = redis.Close() })
	tasks, err := queue.NewClient(cfg.RedisURL)
	if err != nil {
		return in, close, err
	}
	closers = append(closers, func() { _ = tasks.Close() })
	uploads, err := fileStore(cfg)
	if err != nil {
		return in, close, err
	}
	email := mail.NewSMTP(cfg.Mail)
	texts, err := sms.New(cfg.SMS, email)
	if err != nil {
		return in, close, err
	}
	var browsers push.Sender
	if p := cfg.Push; p != nil {
		browsers = push.New(push.Options{Keys: p.Keys, Subject: p.Subject, Insecure: p.AllowPrivate})
	}
	return app.Infrastructure{
		Push:   browsers,
		Config: cfg, Logger: log, DB: db, Redis: redis, Queue: tasks, Mail: email, SMS: texts, Storage: uploads,
		Providers: providers.Configured(cfg.Providers, providers.Real),
	}, close, nil
}

// listen runs something that hears of events until ctx ends, starting it again after a failure.
func listen(ctx context.Context, log *slog.Logger, failure string, run func(context.Context) error) {
	for ctx.Err() == nil {
		if err := run(ctx); err != nil {
			log.Warn(failure, "error", err.Error())
			time.Sleep(time.Second)
		}
	}
}

// How often the worker looks for messages to try again, and how many it sends at once.
const (
	sweepEvery  = 15 * time.Second
	concurrency = 10
)

func work(ctx context.Context, cfg config.Config, watched observed) error {
	log := watched.log
	in, closeAll, err := open(ctx, cfg, log, database.Traced(watched.tracer.Queries()))
	if err != nil {
		return err
	}
	defer closeAll()
	in.Metrics, in.Reporter, in.Tracer = watched.metrics, watched.reporter, watched.tracer
	modules, err := app.NewModules(in)
	if err != nil {
		return err
	}
	go listen(ctx, log, "changes made elsewhere are not heard", modules.Changes.Run)
	worker, err := queue.NewWorker(cfg.RedisURL, log, concurrency)
	if err != nil {
		return err
	}
	app.WatchDatabase(watched.metrics, in)
	stopMetrics, err := serveMetrics(cfg.MetricsAddr, watched)
	if err != nil {
		return err
	}
	defer stopMetrics()
	// job runs one of the worker's jobs, counted and timed. A job cut off by stopping is not a fault.
	counted := func(ctx context.Context, name string, run func(context.Context) error) error {
		return watched.metrics.Job(ctx, name, func(ctx context.Context) error { return watched.tracer.Job(ctx, name, run) })
	}
	job := func(ctx context.Context, name, failure string, run func(context.Context) error) {
		if err := counted(ctx, name, run); err != nil && ctx.Err() == nil {
			log.Error(failure, "error", err.Error())
		}
	}
	deliver := func(ctx context.Context, id uuid.UUID) error {
		return counted(ctx, "delivery", func(ctx context.Context) error {
			err := modules.Dispatcher.Deliver(ctx, id)
			if err != nil && ctx.Err() == nil {
				log.Error("delivery failed", "error", err.Error())
			}
			return err
		})
	}
	if err := worker.Start(deliver); err != nil {
		return fmt.Errorf("start worker: %w", err)
	}
	defer worker.Stop()
	log.Info("working", "environment", string(cfg.Env))

	go func() {
		defer crash(log, watched.close)
		repeat(ctx, pruneEvery, func() {
			job(ctx, "prune", "removing old records failed", func(ctx context.Context) error {
				removed, err := app.Prune(ctx, modules, time.Now())
				if ctx.Err() == nil {
					log.Info("removed old records", "removed", removed)
				}
				return err
			})
		})
	}()

	for _, part := range modules.Added {
		for _, its := range part.Jobs {
			go func() {
				defer crash(log, watched.close)
				repeat(ctx, its.Every, func() { job(ctx, its.Name, its.Failure, its.Run) })
			}()
		}
	}

	repeat(ctx, sweepEvery, func() {
		// The dashboard shows whether a worker runs.
		if err := app.Beat(ctx, in.Redis); err != nil && ctx.Err() == nil {
			log.Warn("could not say that the worker runs", "error", err.Error())
		}
		job(ctx, "role_news", "could not tell people their role changed", modules.RoleNews.Send)
		job(ctx, "sweep", "could not look for waiting messages", modules.Dispatcher.Sweep)
	})
	log.Info("shutting down")
	return nil
}

// repeat does something at once, and then every so often until ctx ends. What fails is tried again the next time.
func repeat(ctx context.Context, pace time.Duration, do func()) {
	every := time.NewTicker(pace)
	defer every.Stop()
	for ctx.Err() == nil {
		do()
		select {
		case <-ctx.Done():
		case <-every.C:
		}
	}
}

func serve(ctx context.Context, cfg config.Config, watched observed) error {
	log := watched.log
	in, closeAll, err := open(ctx, cfg, log, database.Traced(watched.tracer.Queries()))
	if err != nil {
		return err
	}
	defer closeAll()
	in.Metrics, in.Reporter, in.Tracer = watched.metrics, watched.reporter, watched.tracer
	modules, err := app.NewModules(in)
	if err != nil {
		return err
	}
	db, redis := in.DB, in.Redis
	app.WatchDatabase(watched.metrics, in)
	app.WatchApplication(watched.metrics, in, modules)
	stopMetrics, err := serveMetrics(cfg.MetricsAddr, watched)
	if err != nil {
		return err
	}
	defer stopMetrics()

	schema, err := db.SchemaCheck(installed.Migrations()...)
	if err != nil {
		return err
	}
	// Open screens hear of new notifications until the server stops; their connections then end, so that it can.
	go listen(ctx, log, "live notifications stopped", modules.Hub.Run)
	// What another instance changes is read afresh at once.
	go listen(ctx, log, "changes made elsewhere are not heard", modules.Changes.Run)

	router, err := app.NewRouter(app.RouterOptions{
		Config:  cfg,
		Logger:  log,
		Modules: modules,
		Checks: []health.Check{
			{Name: "database", Run: db.Ping},
			{Name: "schema", Run: schema},
			{Name: "cache", Run: cache.Ping(redis)},
			{Name: "storage", Run: in.Storage.Check},
		},
	})
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	log.Info("serving", "address", listener.Addr().String(), "environment", string(cfg.Env))

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	// Let requests in progress finish.
	log.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func migrate(ctx context.Context, cfg config.Config, args []string, appRole string, out io.Writer) (err error) {
	if len(args) == 0 {
		return errors.New(usage)
	}
	var act func(*database.Migrator) error
	switch {
	case args[0] == "up" && len(args) == 1:
		act = (*database.Migrator).Up
	case args[0] == "version" && len(args) == 1:
		act = func(*database.Migrator) error { return nil }
	case args[0] == "down" && len(args) == 2 && args[1] == "all":
		if cfg.IsProduction() {
			return errors.New("removing every table is refused in production")
		}
		act = (*database.Migrator).DownAll
	case args[0] == "down" && (len(args) == 2 || len(args) == 3):
		steps, convErr := strconv.Atoi(args[1])
		if convErr != nil || steps <= 0 {
			return errors.New("say how many migrations to undo, as a positive number or all")
		}
		// The core's, unless a module is named.
		module := ""
		if len(args) == 3 {
			module = args[2]
		}
		act = func(m *database.Migrator) error { return m.Down(module, steps) }
	default:
		return errors.New(usage)
	}

	migrator, err := database.NewMigrator(cfg.DatabaseURL, installed.Migrations()...)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, migrator.Close()) }()
	if err := act(migrator); err != nil {
		return err
	}
	standings, err := migrator.Standings()
	if err != nil {
		return err
	}
	// After the tables exist, so that new ones are covered.
	if args[0] == "up" && appRole != "" {
		if err := database.GrantRuntime(ctx, cfg.DatabaseURL, appRole); err != nil {
			return err
		}
	}
	for _, s := range standings {
		name := s.Name
		if name == "" {
			name = "database"
		}
		if _, err := fmt.Fprintf(out, "%s is at migration %d (dirty: %t)\n", name, s.Version, s.Dirty); err != nil {
			return err
		}
	}
	return nil
}

func seed(ctx context.Context, cfg config.Config, log *slog.Logger, password string, out io.Writer) error {
	if cfg.IsProduction() {
		return errors.New("sample accounts are refused in production")
	}
	if password == "" {
		return errors.New("set SEED_PASSWORD to the password the sample accounts should have")
	}
	in, closeAll, err := open(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeAll()
	modules, err := app.NewModules(in)
	if err != nil {
		return err
	}
	made, err := app.Seed(ctx, in.DB, modules, password)
	if err != nil {
		return err
	}
	if err := app.SeedModules(ctx, in.DB, modules); err != nil {
		return fmt.Errorf("sample records: %w", err)
	}
	if len(made) == 0 {
		_, err = fmt.Fprintln(out, "the sample accounts exist already")
		return err
	}
	for _, email := range made {
		if _, err := fmt.Fprintln(out, "made", email); err != nil {
			return err
		}
	}
	return nil
}

// appoint gives someone every permission. The invitation it may send is delivered by the worker.
func appoint(ctx context.Context, cfg config.Config, log *slog.Logger, args []string, out io.Writer) error {
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: server administrator EMAIL [NAME]")
	}
	name := ""
	if len(args) == 2 {
		name = args[1]
	}
	in, closeAll, err := open(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeAll()
	modules, err := app.NewModules(in)
	if err != nil {
		return err
	}
	done, err := modules.People.Appoint(ctx, args[0], name)
	if err != nil {
		return err
	}
	message := "the account is an administrator now"
	if done == admin.AppointedByInvitation {
		message = "an invitation is on its way: the worker sends it, and following it sets the password"
	}
	_, err = fmt.Fprintln(out, message)
	return err
}

// How often the worker removes records that have been kept long enough.
const pruneEvery = 24 * time.Hour

func healthcheck(ctx context.Context, address string) error {
	if address == "" {
		address = ":8080"
	}
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/healthz", nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health answered %d", response.StatusCode)
	}
	return nil
}
