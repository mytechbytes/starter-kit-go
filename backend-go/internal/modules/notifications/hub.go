package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Redis carries "something changed" between the instances of the application. Nothing about a notification travels
// that way: a screen that hears it asks for the list, as itself.
const channelPrefix = "notify:"

// streamsEach is how many screens one person may keep listening on one instance.
const streamsEach = 8

// ErrTooManyListeners means the person has as many screens listening as one may.
var ErrTooManyListeners = errors.New("too many screens are listening")

// Hub tells the screens connected to this instance that their notifications changed.
type Hub struct {
	client *redis.Client
	logger *slog.Logger

	mu        sync.Mutex
	listeners map[uuid.UUID]map[chan struct{}]struct{}
	closed    bool
	ready     chan struct{}
	once      sync.Once
}

// NewHub returns a Hub on a Redis client. Run must be called for it to hear anything.
func NewHub(client *redis.Client, logger *slog.Logger) *Hub {
	return &Hub{client: client, logger: logger, listeners: map[uuid.UUID]map[chan struct{}]struct{}{}, ready: make(chan struct{})}
}

// Publish says that a person's notifications changed. A screen that misses it catches up when it next asks.
func (h *Hub) Publish(ctx context.Context, userID uuid.UUID) {
	if err := h.client.Publish(ctx, channelPrefix+userID.String(), "").Err(); err != nil {
		h.logger.WarnContext(ctx, "open screens not told of a notification", "error", err.Error())
	}
}

// Ready is closed once Run hears what is published.
func (h *Hub) Ready() <-chan struct{} { return h.ready }

// Run listens until ctx ends, then closes every listener so that their connections finish.
func (h *Hub) Run(ctx context.Context) error {
	// Stopped for good only when asked to stop: after a failure Run can be called again.
	defer func() {
		if ctx.Err() != nil {
			h.close()
		}
	}()
	subscription := h.client.PSubscribe(ctx, channelPrefix+"*")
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
				return fmt.Errorf("listen for notifications: the subscription ended")
			}
			switch m := received.(type) {
			case *redis.Subscription:
				// Also after reconnecting: what was published meanwhile is lost, so everyone looks again.
				h.once.Do(func() { close(h.ready) })
				h.signalAll()
			case *redis.Message:
				if id, err := uuid.Parse(strings.TrimPrefix(m.Channel, channelPrefix)); err == nil {
					h.signal(id)
				}
			}
		}
	}
}

// Listen returns a channel that receives when the person's notifications change, and is closed when the hub stops.
// Call the second result when done.
func (h *Hub) Listen(userID uuid.UUID) (<-chan struct{}, func(), error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Room for one: several changes before the screen looks are one look.
	ch := make(chan struct{}, 1)
	if h.closed {
		close(ch)
		return ch, func() {}, nil
	}
	if len(h.listeners[userID]) >= streamsEach {
		return nil, nil, ErrTooManyListeners
	}
	if h.listeners[userID] == nil {
		h.listeners[userID] = map[chan struct{}]struct{}{}
	}
	h.listeners[userID][ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.listeners[userID], ch)
		if len(h.listeners[userID]) == 0 {
			delete(h.listeners, userID)
		}
	}, nil
}

func (h *Hub) signal(userID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.listeners[userID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *Hub) signalAll() {
	h.mu.Lock()
	ids := make([]uuid.UUID, 0, len(h.listeners))
	for id := range h.listeners {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	for _, id := range ids {
		h.signal(id)
	}
}

func (h *Hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for _, listeners := range h.listeners {
		for ch := range listeners {
			close(ch)
		}
	}
	h.listeners = map[uuid.UUID]map[chan struct{}]struct{}{}
}
