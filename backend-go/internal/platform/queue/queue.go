// Package queue hands work to the worker process. It is the only code that knows Asynq, so that it can be replaced.
package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const deliverTask = "delivery:send"

// Client asks the worker to do things.
type Client struct{ client *asynq.Client }

// NewClient connects to the Redis at url.
func NewClient(url string) (*Client, error) {
	options, err := redisOptions(url)
	if err != nil {
		return nil, err
	}
	return &Client{client: asynq.NewClient(options)}, nil
}

func redisOptions(url string) (asynq.RedisConnOpt, error) {
	options, err := asynq.ParseRedisURI(url)
	if err != nil {
		return nil, errors.New("REDIS_URL is not a Redis address")
	}
	return options, nil
}

// Close releases the connection.
func (c *Client) Close() error { return c.client.Close() }

// Deliver asks for a stored message to be sent. Retrying is the business of whoever stored it, which knows what was
// sent: the queue never repeats a task.
func (c *Client) Deliver(ctx context.Context, id uuid.UUID) error {
	task := asynq.NewTask(deliverTask, id[:], asynq.MaxRetry(0), asynq.Timeout(time.Minute))
	if _, err := c.client.EnqueueContext(ctx, task); err != nil {
		return fmt.Errorf("queue delivery: %w", err)
	}
	return nil
}

// Worker does the queued work.
type Worker struct{ server *asynq.Server }

// NewWorker connects to the Redis at url.
func NewWorker(url string, logger *slog.Logger, concurrency int) (*Worker, error) {
	options, err := redisOptions(url)
	if err != nil {
		return nil, err
	}
	return &Worker{server: asynq.NewServer(options, asynq.Config{Concurrency: concurrency, Logger: asynqLog{logger}, LogLevel: asynq.WarnLevel})}, nil
}

// Start begins taking tasks, handing each delivery to deliver. It returns at once.
func (w *Worker) Start(deliver func(context.Context, uuid.UUID) error) error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(deliverTask, func(ctx context.Context, task *asynq.Task) error {
		id, err := uuid.FromBytes(task.Payload())
		if err != nil {
			return fmt.Errorf("delivery id: %w", err)
		}
		return deliver(ctx, id)
	})
	return w.server.Start(mux)
}

// Stop lets tasks in progress finish.
func (w *Worker) Stop() { w.server.Shutdown() }

type asynqLog struct{ logger *slog.Logger }

func (l asynqLog) Debug(args ...any) { l.logger.Debug(fmt.Sprint(args...)) }
func (l asynqLog) Info(args ...any)  { l.logger.Info(fmt.Sprint(args...)) }
func (l asynqLog) Warn(args ...any)  { l.logger.Warn(fmt.Sprint(args...)) }
func (l asynqLog) Error(args ...any) { l.logger.Error(fmt.Sprint(args...)) }
func (l asynqLog) Fatal(args ...any) { l.logger.Error(fmt.Sprint(args...)) }
