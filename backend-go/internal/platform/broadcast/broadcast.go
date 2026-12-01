// Package broadcast tells every instance of the application that something one of them keeps in memory is out of date.
// Only the name of what changed travels. What is missed, as while Redis is away, is caught up with when listening
// resumes, and each cache grows stale of its own accord as well.
package broadcast

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const channelPrefix = "changed:"

// Bus carries the news between instances.
type Bus struct {
	client *redis.Client
	logger *slog.Logger

	mu    sync.Mutex
	heard map[string][]func()
	ready chan struct{}
	once  sync.Once
}

// New returns a Bus on a Redis client. Run must be called for it to hear anything.
func New(client *redis.Client, logger *slog.Logger) *Bus {
	return &Bus{client: client, logger: logger, heard: map[string][]func(){}, ready: make(chan struct{})}
}

// On has forget called when the topic changes anywhere.
func (b *Bus) On(topic string, forget func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.heard[topic] = append(b.heard[topic], forget)
}

// Say tells every instance, this one included, that the topic changed. A failure is logged and goes no further: the
// change is made, and the others see it when their caches next grow stale.
func (b *Bus) Say(ctx context.Context, topic string) {
	// The change is committed: a caller who has left does not keep the others from hearing of it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := b.client.Publish(ctx, channelPrefix+topic, "").Err(); err != nil {
		b.logger.WarnContext(ctx, "other instances not told of a change", "topic", topic, "error", err.Error())
	}
}

// Ready is closed once Run hears what is said.
func (b *Bus) Ready() <-chan struct{} { return b.ready }

// call runs what waits for a topic, or for every topic if it is empty.
func (b *Bus) call(topic string) {
	b.mu.Lock()
	var waiting []func()
	for name, funcs := range b.heard {
		if topic == "" || name == topic {
			waiting = append(waiting, funcs...)
		}
	}
	b.mu.Unlock()
	for _, forget := range waiting {
		forget()
	}
}

// Run listens until ctx ends. After a failure it can be called again.
func (b *Bus) Run(ctx context.Context) error {
	subscription := b.client.PSubscribe(ctx, channelPrefix+"*")
	defer func() { _ = subscription.Close() }()
	messages := subscription.ChannelWithSubscriptions()
	for {
		select {
		case <-ctx.Done():
			return nil
		case received, open := <-messages:
			if !open {
				if ctx.Err() != nil {
					return nil
				}
				return errors.New("listen for changes: the subscription ended")
			}
			switch m := received.(type) {
			case *redis.Subscription:
				// Also after reconnecting: what was said meanwhile is lost, so everything is read afresh.
				b.call("")
				b.once.Do(func() { close(b.ready) })
			case *redis.Message:
				b.call(strings.TrimPrefix(m.Channel, channelPrefix))
			}
		}
	}
}
