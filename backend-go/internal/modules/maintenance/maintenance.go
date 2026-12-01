// Package maintenance is the switch that stops changes while the application is worked on. While it is on, everyone is
// told, and the server refuses to change anything except for those allowed to keep working. Looking, signing in and
// signing out go on.
package maintenance

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

const (
	// Update switches maintenance mode.
	Update rbac.Permission = "platform:maintenance.mode.update"
	// Bypass lets its holder keep making changes while it is on.
	Bypass rbac.Permission = "platform:maintenance.mode.bypass"
)

// MaxMessage is how long a notice may be.
const MaxMessage = 500

// State is the switch and what is said while it is on.
type State struct {
	Enabled bool
	// Messages is the notice by language; empty for the program's own words.
	Messages map[string]string
	// ExpectedEnd is only told to people: nothing switches itself off.
	ExpectedEnd *time.Time
	StartedAt   *time.Time
	UpdatedAt   *time.Time
	UpdatedBy   *uuid.UUID
	// UpdatedByName is read with the state.
	UpdatedByName string
}

// Repository stores the one state.
type Repository interface {
	// Lock makes changes wait for each other until the transaction ends.
	Lock(context.Context) error
	// Get returns the zero State if the switch was never used.
	Get(context.Context) (State, error)
	Save(context.Context, State) error
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Languages says which languages there are.
type Languages interface {
	Known(ctx context.Context, language string) (bool, error)
}

// Authorizer answers who may keep working.
type Authorizer interface {
	Allowed(ctx context.Context, userID uuid.UUID, permission rbac.Permission) (bool, error)
}

// Service holds the rules for the switch.
type Service struct {
	tx         database.Transactor
	repository Repository
	auditor    Auditor
	languages  Languages
	access     Authorizer
	// How long what was read is believed, so that a switch made on another instance arrives.
	keep time.Duration
	// told, if set, hears of every change, so that other instances read afresh too.
	told func(context.Context)

	mu    sync.Mutex
	known *State
	until time.Time
}

// NewService returns a Service.
func NewService(tx database.Transactor, repository Repository, auditor Auditor, languages Languages, access Authorizer) *Service {
	return &Service{tx: tx, repository: repository, auditor: auditor, languages: languages, access: access, keep: 15 * time.Second}
}

// Current returns the state.
func (s *Service) Current(ctx context.Context) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known != nil && time.Now().Before(s.until) {
		return s.known.clone(), nil
	}
	state, err := s.repository.Get(ctx)
	if err != nil {
		return State{}, err
	}
	s.known, s.until = &state, time.Now().Add(s.keep)
	return state.clone(), nil
}

func (s State) clone() State {
	s.Messages = maps.Clone(s.Messages)
	return s
}

// Forget makes the next use read the switch again.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known = nil
}

// Change is the switch as it is to be.
type Change struct {
	Enabled     bool
	Messages    map[string]string
	ExpectedEnd *time.Time
}

func (s *Service) check(ctx context.Context, change *Change) error {
	problems := map[string]string{}
	messages := map[string]string{}
	for _, language := range slices.Sorted(maps.Keys(change.Messages)) {
		text := strings.TrimSpace(change.Messages[language])
		if text == "" {
			continue
		}
		known, err := s.languages.Known(ctx, language)
		if err != nil {
			return err
		}
		switch {
		case !known:
			problems["messages"] = "There is no such language."
		case utf8.RuneCountInString(text) > MaxMessage:
			problems["messages."+language] = "Use at most 500 characters."
		}
		messages[language] = text
	}
	change.Messages = messages
	if !change.Enabled {
		change.ExpectedEnd = nil
	}
	if change.ExpectedEnd != nil && !change.ExpectedEnd.After(time.Now()) {
		problems["expectedEnd"] = "Choose a time still to come."
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	return nil
}

// Set switches maintenance mode, or changes what it says.
func (s *Service) Set(ctx context.Context, change Change) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	defer s.afresh(ctx)
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repository.Lock(ctx); err != nil {
			return err
		}
		was, err := s.repository.Get(ctx)
		if err != nil {
			return err
		}
		// A time that has passed since it was set may be sent back unchanged.
		if change.ExpectedEnd != nil && was.ExpectedEnd != nil && change.ExpectedEnd.Equal(*was.ExpectedEnd) && !change.ExpectedEnd.After(time.Now()) {
			change.ExpectedEnd = nil
		}
		if err := s.check(ctx, &change); err != nil {
			return err
		}
		sameEnd := (change.ExpectedEnd == nil) == (was.ExpectedEnd == nil) && (change.ExpectedEnd == nil || change.ExpectedEnd.Equal(*was.ExpectedEnd))
		switched := change.Enabled != was.Enabled
		if !switched && sameEnd && maps.Equal(change.Messages, was.Messages) {
			return nil
		}
		now := time.Now()
		next := State{Enabled: change.Enabled, Messages: change.Messages, ExpectedEnd: change.ExpectedEnd, UpdatedBy: &who.UserID}
		switch {
		case !change.Enabled:
		case was.Enabled:
			next.StartedAt = was.StartedAt
		default:
			next.StartedAt = &now
		}
		if err := s.repository.Save(ctx, next); err != nil {
			return err
		}
		action := "maintenance.notice_changed"
		switch {
		case switched && change.Enabled:
			action = "maintenance.started"
		case switched:
			action = "maintenance.ended"
		}
		return s.auditor.Record(ctx, audit.Entry{Category: audit.Admin, Action: action, TargetType: "maintenance"})
	})
}

// Refusal is the answer to a change asked for during maintenance.
func Refusal() *httpx.Error {
	return httpx.New(503, httpx.CodeMaintenance, "The application is being maintained. Nothing can be changed for now.")
}

// Check refuses a change while maintenance mode is on, unless the caller may keep working.
func (s *Service) Check(ctx context.Context) error {
	state, err := s.Current(ctx)
	if err != nil || !state.Enabled {
		return err
	}
	if who, ok := principal.From(ctx); ok && who.Impersonator == nil {
		allowed, err := s.access.Allowed(ctx, who.UserID, Bypass)
		if err != nil || allowed {
			return err
		}
	}
	return Refusal()
}

// OnChange has told called after every change.
func (s *Service) OnChange(told func(context.Context)) { s.told = told }

// afresh forgets what is held, here and, through told, everywhere.
func (s *Service) afresh(ctx context.Context) {
	s.Forget()
	if s.told != nil {
		s.told(ctx)
	}
}
