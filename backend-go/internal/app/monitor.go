package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"starterkit/internal/modules/admin"
	"starterkit/internal/platform/health"
)

// The worker says that it is running by renewing this mark, which fades if it stops.
const (
	workerMark = "starterkit:worker:alive"
	markLasts  = time.Minute
)

// Beat marks the worker as running. It calls this more often than the mark lasts.
func Beat(ctx context.Context, client *redis.Client) error {
	return client.Set(ctx, workerMark, "1", markLasts).Err()
}

// monitor tells the dashboard how what the application depends on is doing: the checks that say whether it can serve,
// the worker, and the sending of messages. Reasons are not given, only what is wrong in general words.
type monitor struct {
	checks []health.Check
	redis  *redis.Client
	reader admin.Reader
}

// Health implements admin.Monitor.
func (m monitor) Health(ctx context.Context) []admin.HealthItem {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	out := make([]admin.HealthItem, len(m.checks))
	var wait sync.WaitGroup
	for i, check := range m.checks {
		wait.Go(func() {
			out[i] = admin.HealthItem{Name: check.Name, Status: admin.Healthy}
			if check.Run(ctx) != nil {
				out[i].Status, out[i].Detail = admin.Down, "It does not answer as it should. The log says why."
			}
		})
	}
	wait.Wait()

	worker := admin.HealthItem{Name: "worker", Status: admin.Healthy}
	switch err := m.redis.Get(ctx, workerMark).Err(); {
	case errors.Is(err, redis.Nil):
		worker.Status, worker.Detail = admin.Down, "No worker has been heard from for a minute: messages wait and nothing is billed."
	case err != nil:
		worker.Status, worker.Detail = admin.Degraded, "Whether a worker runs cannot be told."
	}

	messages := admin.HealthItem{Name: "messages", Status: admin.Healthy}
	delivery, err := m.reader.Delivery(ctx)
	switch {
	case err != nil:
		messages.Status, messages.Detail = admin.Degraded, "How sending goes cannot be told."
	case delivery.Waiting > 0 || delivery.Failed > 0:
		messages.Status = admin.Degraded
		messages.Detail = fmt.Sprintf("%d waiting longer than five minutes, %d given up in the last day.", delivery.Waiting, delivery.Failed)
	}
	return append(out, worker, messages)
}
