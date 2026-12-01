// Package principal says who is making a request. Only authentication middleware puts one in a context.
package principal

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrNotSignedIn means a request carries no sign-in that still holds.
var ErrNotSignedIn = errors.New("not signed in")

// ErrViewEnded means a request comes with a view of someone else's account that no longer holds. It is not read as
// coming from whoever was looking: their screen shows another person's, and what it asks must not be done as them.
var ErrViewEnded = errors.New("the view of another account has ended")

// Principal is a signed-in caller. It carries no permissions: those are read when needed, so a change applies at once.
type Principal struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
	// ActiveTeamID is the team the person is looking at. A convenience for screens, never evidence of access.
	ActiveTeamID *uuid.UUID
	// Impersonator is set while someone else looks at the application as this person. UserID and SessionID are then
	// the view's: what may be seen is what this person may see, and nothing may be changed.
	Impersonator *Impersonator
	// Key is set when a program calls with an API key. UserID is then who made the key, whose name what it does is
	// done in: and it may do no more than the key says, in the key's team, nor than that person still can.
	Key *Key
}

// Key is the API key a request was made with.
type Key struct {
	ID     uuid.UUID
	Name   string
	TeamID uuid.UUID
	// Permissions are the most the key may do, as "team:module.resource.action".
	Permissions []string
}

// Impersonator is who is looking as someone else.
type Impersonator struct {
	UserID uuid.UUID
	// SessionID is their own sign-in, from which the view was started.
	SessionID uuid.UUID
	// Until is when the view ends.
	Until time.Time
}

type key struct{}

// With attaches p to ctx.
func With(ctx context.Context, p Principal) context.Context { return context.WithValue(ctx, key{}, p) }

// From returns the caller, and false if nobody is signed in.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(key{}).(Principal)
	return p, ok
}
