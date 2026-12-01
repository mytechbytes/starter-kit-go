// Package audit keeps the append-only record of what happened and who did it.
package audit

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Category groups entries, so that for example a person's security activity can be shown on its own.
type Category string

const (
	Security Category = "security"
	Account  Category = "account"
	Team     Category = "team"
	Admin    Category = "admin"
)

// Entry is one thing that happened. Metadata must never hold passwords, tokens or codes.
type Entry struct {
	Category   Category
	Action     string // such as "team.created"
	TargetType string // such as "team"
	TargetID   *uuid.UUID
	TeamID     *uuid.UUID
	Metadata   map[string]any
}

// Record is an Entry together with who did it and from where.
type Record struct {
	Entry
	ID uuid.UUID
	// ActorID is empty for what the system did itself.
	ActorID *uuid.UUID
	Request requestmeta.Meta
}

// Item is a recorded action as lists show it.
type Item struct {
	ID     uuid.UUID
	Action string
	At     time.Time
}

// Repository stores records. It offers no way to change or remove one.
type Repository interface {
	Insert(context.Context, Record) error
	ListByActor(ctx context.Context, actorID uuid.UUID, limit int) ([]Item, error)
	// SecurityEvents returns a page of what concerns a person's account, and how many there are.
	SecurityEvents(ctx context.Context, userID uuid.UUID, ascending bool, limit, offset int) ([]Event, int, error)
}

// Event is a recorded action with where it came from.
type Event struct {
	ID        uuid.UUID
	Action    string
	At        time.Time
	IP        string
	UserAgent string
}

// Recorder writes entries.
type Recorder struct {
	repository Repository
	// hearers are told of each entry, in the transaction that records it.
	hearers []func(context.Context, Record) error
}

// OnRecord has hear told of every entry from now on, inside the same transaction: what it stores is kept only if the
// entry is. Add them while the application is put together, before anything is recorded.
func (r *Recorder) OnRecord(hear func(context.Context, Record) error) {
	r.hearers = append(r.hearers, hear)
}

// NewRecorder returns a Recorder storing in repository.
func NewRecorder(repository Repository) *Recorder { return &Recorder{repository: repository} }

// Record stores entry. Called inside a transaction, it is kept only if the change it describes is.
// The actor is the signed-in caller, taken from ctx and never from the entry.
func (r *Recorder) Record(ctx context.Context, entry Entry) error {
	if entry.Category == "" || entry.Action == "" || entry.TargetType == "" {
		return errors.New("audit entry needs a category, an action and a target type")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("audit id: %w", err)
	}
	record := Record{Entry: entry, ID: id, Request: requestmeta.From(ctx)}
	if caller, ok := principal.From(ctx); ok {
		record.ActorID = &caller.UserID
		// What a program did is told apart from what its maker did by hand.
		if key := caller.Key; key != nil {
			metadata := map[string]any{"apiKey": key.ID, "apiKeyName": key.Name}
			maps.Copy(metadata, entry.Metadata)
			record.Metadata = metadata
		}
	}
	if err := r.repository.Insert(ctx, record); err != nil {
		return fmt.Errorf("record %s: %w", entry.Action, err)
	}
	for _, hear := range r.hearers {
		if err := hear(ctx, record); err != nil {
			return fmt.Errorf("tell of %s: %w", entry.Action, err)
		}
	}
	return nil
}

// ByActor returns the newest things a person did.
func (r *Recorder) ByActor(ctx context.Context, actorID uuid.UUID, limit int) ([]Item, error) {
	return r.repository.ListByActor(ctx, actorID, limit)
}

// SecurityEvents returns a page of what concerns a person's account.
func (r *Recorder) SecurityEvents(ctx context.Context, userID uuid.UUID, ascending bool, limit, offset int) ([]Event, int, error) {
	return r.repository.SecurityEvents(ctx, userID, ascending, limit, offset)
}
