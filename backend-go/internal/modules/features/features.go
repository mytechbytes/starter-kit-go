// Package features switches parts of the application on and off for everyone. Some features are built into the program,
// which checks them itself; an administrator may add further flags for new code, or an application elsewhere, to ask
// about.
package features

import (
	"context"
	"errors"
	"net/http"
	"regexp"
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

// What guards the flags.
const (
	Read   rbac.Permission = "platform:features.flag.read"
	Update rbac.Permission = "platform:features.flag.update"
)

// The features the program itself asks about.
const (
	TeamCreation  = "team_creation"
	SocialSignIn  = "social_sign_in"
	MobileSignIn  = "mobile_sign_in"
	PasskeySignIn = "passkey_sign_in"
)

// Definition is a feature built into the program. It is on until someone switches it off.
type Definition struct{ Key, Name, Description string }

// BuiltIn lists the core's, in the order screens show them; each module adds its own with Define. Adding one is all it
// takes for it to be listed and switched; the code it covers asks Enabled.
var BuiltIn = []Definition{
	{TeamCreation, "Creating teams", "People making teams of their own. Teams that exist, and personal teams, stay as they are."},
	{SocialSignIn, "Sign-in with Google, Microsoft and Apple", "Anyone who signs in no other way cannot sign in while it is off."},
	{MobileSignIn, "Sign-in with a mobile number", "Anyone who signs in no other way cannot sign in while it is off."},
	{PasskeySignIn, "Sign-in with passkeys", "Anyone who signs in no other way cannot sign in while it is off."},
}

// MaxAdded is how many flags may be added.
const MaxAdded = 200

// Flag is a feature and whether it is on.
type Flag struct {
	Audience
	Key, Name, Description string
	Enabled, BuiltIn       bool
	// UpdatedAt and UpdatedBy say who last changed it; empty for a built-in feature never switched.
	UpdatedAt *time.Time
	UpdatedBy string
}

// Entry is what is stored about a flag.
type Entry struct {
	Audience
	Key, Name, Description string
	Enabled                bool
	UpdatedBy              *uuid.UUID
	UpdatedByName          string
	UpdatedAt              time.Time
}

// ErrExists means there is a flag of that key already.
var ErrExists = errors.New("there is a flag of that key")

// Repository stores flags.
type Repository interface {
	// Teams lists the teams whose names hold the words, for a flag to name.
	Teams(ctx context.Context, words string) ([]Choice, error)
	// Lock makes changes wait for each other until the transaction ends.
	Lock(context.Context) error
	List(context.Context) ([]Entry, error)
	// Insert returns ErrExists.
	Insert(context.Context, Entry) error
	Save(context.Context, Entry) error
	Delete(ctx context.Context, key string) (bool, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Service holds the rules for flags.
type Service struct {
	plans      TeamPlans
	tx         database.Transactor
	repository Repository
	auditor    Auditor
	// How long what was read is believed, so that a change made on another instance arrives.
	keep time.Duration
	// told, if set, hears of every change, so that other instances read afresh too.
	told func(context.Context)
	// builtIn are the features of the program: the core's, then those of its modules.
	builtIn []Definition

	mu    sync.Mutex
	known []Flag
	until time.Time
}

// NewService returns a Service.
func NewService(tx database.Transactor, repository Repository, auditor Auditor) *Service {
	return &Service{tx: tx, repository: repository, auditor: auditor, keep: 15 * time.Second, builtIn: slices.Clone(BuiltIn)}
}

// Define adds the features of a module to those built into the program. It is done as the program starts.
func (s *Service) Define(features ...Definition) {
	s.builtIn = append(s.builtIn, features...)
	s.Forget()
}

func (s *Service) definitionOf(key string) (Definition, bool) {
	i := slices.IndexFunc(s.builtIn, func(d Definition) bool { return d.Key == key })
	if i < 0 {
		return Definition{}, false
	}
	return s.builtIn[i], true
}

// merge is every flag: the built-in ones as stored or as the program says, then those added, in order of their keys.
func (s *Service) merge(stored []Entry) []Flag {
	byKey := make(map[string]Entry, len(stored))
	for _, e := range stored {
		byKey[e.Key] = e
	}
	flag := func(e Entry) Flag {
		at := e.UpdatedAt
		return Flag{
			Audience: e.Audience, Key: e.Key, Name: e.Name, Description: e.Description, Enabled: e.Enabled, UpdatedAt: &at,
			UpdatedBy: e.UpdatedByName,
		}
	}
	out := make([]Flag, 0, len(s.builtIn)+len(stored))
	for _, d := range s.builtIn {
		f := Flag{Key: d.Key, Enabled: true}
		if e, found := byKey[d.Key]; found {
			f = flag(e)
		}
		f.Name, f.Description, f.BuiltIn = d.Name, d.Description, true
		out = append(out, f)
	}
	for _, e := range stored {
		// A row left by a built-in feature since removed from the program has no name, and is no flag.
		if _, builtIn := s.definitionOf(e.Key); !builtIn && e.Name != "" {
			out = append(out, flag(e))
		}
	}
	return out
}

// All returns every flag.
func (s *Service) All(ctx context.Context) ([]Flag, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known != nil && time.Now().Before(s.until) {
		return slices.Clone(s.known), nil
	}
	stored, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	s.known, s.until = s.merge(stored), time.Now().Add(s.keep)
	return slices.Clone(s.known), nil
}

// Enabled reports whether a feature is on for everyone. One nobody has heard of is off, and so, asked this way, is one
// that is only for some teams.
func (s *Service) Enabled(ctx context.Context, key string) (bool, error) {
	all, err := s.All(ctx)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(all, func(f Flag) bool { return f.Key == key })
	return i >= 0 && all[i].Enabled && !all[i].Targeted, nil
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

// Forget makes the next use read the flags again.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known = nil
}

var keyForm = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,59}$`)

func checkWords(name, description *string) map[string]string {
	problems := map[string]string{}
	*name, *description = strings.TrimSpace(*name), strings.TrimSpace(*description)
	if n := utf8.RuneCountInString(*name); n == 0 || n > 80 {
		problems["name"] = "Enter a name of at most 80 characters."
	}
	if utf8.RuneCountInString(*description) > 300 {
		problems["description"] = "Use at most 300 characters."
	}
	return problems
}

// change runs a change to the flags, one at a time, and has them read afresh afterwards.
func (s *Service) change(ctx context.Context, work func(ctx context.Context, all []Flag, by uuid.UUID) error) error {
	who, ok := principal.From(ctx)
	if !ok {
		return httpx.Unauthorized()
	}
	defer s.afresh(ctx)
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repository.Lock(ctx); err != nil {
			return err
		}
		stored, err := s.repository.List(ctx)
		if err != nil {
			return err
		}
		return work(ctx, s.merge(stored), who.UserID)
	})
}

func (s *Service) record(ctx context.Context, action, key string) error {
	return s.auditor.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: action, TargetType: "feature_flag", Metadata: map[string]any{"feature": key},
	})
}

// Add makes a new flag, switched off.
func (s *Service) Add(ctx context.Context, key, name, description string) error {
	key = strings.TrimSpace(key)
	problems := checkWords(&name, &description)
	if !keyForm.MatchString(key) {
		problems["key"] = "Use 2 to 60 small letters, digits, dots, dashes or underscores, starting with a letter."
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	taken := httpx.InvalidField("key", "There is a feature of this key already.")
	return s.change(ctx, func(ctx context.Context, all []Flag, by uuid.UUID) error {
		if _, builtIn := s.definitionOf(key); builtIn {
			return taken
		}
		if len(all)-len(s.builtIn) >= MaxAdded {
			return httpx.Conflict("There are as many flags as there can be. Remove one first.")
		}
		err := s.repository.Insert(ctx, Entry{Key: key, Name: name, Description: description, UpdatedBy: &by})
		if errors.Is(err, ErrExists) {
			return taken
		}
		if err != nil {
			return err
		}
		return s.record(ctx, "feature.added", key)
	})
}

// Change is what to alter in a flag; what is nil stays.
type Change struct {
	Enabled           *bool
	Name, Description *string
	Audience          *Audience
}

// Update switches a flag, or renames one that was added.
func (s *Service) Update(ctx context.Context, key string, change Change) error {
	return s.change(ctx, func(ctx context.Context, all []Flag, by uuid.UUID) error {
		i := slices.IndexFunc(all, func(f Flag) bool { return f.Key == key })
		if i < 0 {
			return httpx.NotFound()
		}
		flag := all[i]
		next := Entry{Audience: flag.Audience, Key: key, Name: flag.Name, Description: flag.Description, Enabled: flag.Enabled, UpdatedBy: &by}
		if change.Audience != nil {
			if flag.BuiltIn && change.Audience.Targeted {
				return httpx.InvalidField("audience", "A built-in feature is on for everyone or nobody.")
			}
			next.Audience = *change.Audience
		}
		problems := map[string]string{}
		if checkAudience(&next.Audience, problems); len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		aimed := !next.Audience.equal(flag.Audience) && change.Audience != nil
		if change.Name != nil {
			next.Name = *change.Name
		}
		if change.Description != nil {
			next.Description = *change.Description
		}
		if problems := checkWords(&next.Name, &next.Description); !flag.BuiltIn && len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		renamed := next.Name != flag.Name || next.Description != flag.Description
		if flag.BuiltIn {
			if renamed {
				return httpx.InvalidField("name", "A built-in feature keeps its name and description.")
			}
			next.Name, next.Description = "", ""
		}
		if change.Enabled != nil {
			next.Enabled = *change.Enabled
		}
		switched := next.Enabled != flag.Enabled
		if !switched && !renamed && !aimed {
			return nil
		}
		if err := s.repository.Save(ctx, next); err != nil {
			return err
		}
		if renamed || aimed {
			if err := s.record(ctx, "feature.changed", key); err != nil {
				return err
			}
		}
		if !switched {
			return nil
		}
		action := "feature.switched_off"
		if next.Enabled {
			action = "feature.switched_on"
		}
		return s.record(ctx, action, key)
	})
}

// Remove deletes a flag that was added. Code that asks about it afterwards is told it is off.
func (s *Service) Remove(ctx context.Context, key string) error {
	return s.change(ctx, func(ctx context.Context, _ []Flag, _ uuid.UUID) error {
		if _, builtIn := s.definitionOf(key); builtIn {
			return httpx.Conflict("A built-in feature cannot be removed. Switch it off instead.")
		}
		found, err := s.repository.Delete(ctx, key)
		if err != nil {
			return err
		}
		if !found {
			return httpx.NotFound()
		}
		return s.record(ctx, "feature.removed", key)
	})
}

// Off refuses what a switched-off feature would have done.
func Off() *httpx.Error {
	return httpx.New(http.StatusForbidden, httpx.CodeFeatureOff, "This feature is switched off.")
}

// Require lets requests through only while the feature is on.
func (s *Service) Require(key string, responder httpx.Responder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return responder.Handle(func(w http.ResponseWriter, r *http.Request) error {
			on, err := s.Enabled(r.Context(), key)
			if err != nil {
				return err
			}
			if !on {
				return Off()
			}
			next.ServeHTTP(w, r)
			return nil
		})
	}
}
