package app

import (
	"context"

	"starterkit/internal/platform/metrics"
)

// WatchDatabase adds the figures of this process's database connections.
func WatchDatabase(m *metrics.Metrics, in Infrastructure) {
	state := func(name string, count func() int32) metrics.Reading {
		return metrics.Reading{
			Name: "database_connections", Help: "Connections of this process's pool, by state.", Labels: map[string]string{"state": name},
			Read: func(context.Context) (float64, bool) { return float64(count()), true },
		}
	}
	pool := in.DB.Pool
	m.Watch(
		state("in_use", func() int32 { return pool.Stat().AcquiredConns() }),
		state("idle", func() int32 { return pool.Stat().IdleConns() }),
		state("limit", func() int32 { return pool.Stat().MaxConns() }),
	)
}

// WatchApplication adds figures about the application as a whole: whether a worker runs, and how sending goes. One
// process answers for them, the server, which is there to be asked even when the worker is not.
func WatchApplication(m *metrics.Metrics, in Infrastructure, modules Modules) {
	delivery := func(waiting bool) func(context.Context) (float64, bool) {
		return func(ctx context.Context) (float64, bool) {
			d, err := modules.Reader.Delivery(ctx)
			if waiting {
				return float64(d.Waiting), err == nil
			}
			return float64(d.Failed), err == nil
		}
	}
	m.Watch(
		metrics.Reading{Name: "messages_waiting", Help: "Messages due for more than five minutes and not sent.", Read: delivery(true)},
		metrics.Reading{Name: "messages_given_up_last_day", Help: "Messages given up in the last day.", Read: delivery(false)},
		metrics.Reading{Name: "worker_alive", Help: "1 if a worker was heard from in the last minute.", Read: func(ctx context.Context) (float64, bool) {
			n, err := in.Redis.Exists(ctx, workerMark).Result()
			return float64(n), err == nil
		}},
	)
}
