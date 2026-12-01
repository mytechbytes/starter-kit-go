// Package search finds people, teams and what modules add by what they are called, and shows each caller only what they could
// open anyway. It keeps no index of its own and decides access by the same permissions as the lists it searches.
package search

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
)

// The permissions asked about, each the one that opens the page a result leads to.
const (
	allPeople rbac.Permission = "platform:users.user.read"
	allTeams  rbac.Permission = "platform:teams.team.read"
	members   rbac.Permission = "team:members.member.read"
	ownTeams  rbac.Permission = "team:teams.team.read"
)

// How much may be asked for, and is answered.
const (
	// MinLength is the fewest characters searched for: one would match nearly everything.
	MinLength = 2
	MaxLength = 100
	// Most is how many of each kind are answered.
	Most = 5
)

var limit = ratelimit.Rule{Name: "search", Max: 120, Window: time.Minute}

// Person is someone found. A person found through a team carries the membership that shows them.
type Person struct {
	ID    uuid.UUID
	Name  string
	Email string
	Phone string
	// TeamID and MemberID are set where the caller sees the person as a member of their team, and not otherwise.
	TeamID   *uuid.UUID
	MemberID *uuid.UUID
	TeamName string
}

// Team is a team found.
type Team struct {
	ID        uuid.UUID
	Name      string
	OwnerName string
	Personal  bool
	Archived  bool
}

// Results is what a search finds.
type Results struct {
	People []Person
	Teams  []Team
	// AllTeams says the teams are found as an administrator finds them, who opens them in administration.
	AllTeams bool
	// More are the other kinds, by key.
	More map[string][]any
}

// Kind is one more kind of record to search, as module.Search describes it.
type Kind struct {
	Key         string
	All, InTeam rbac.Permission
	On          func(context.Context) (bool, error)
	Everywhere  func(ctx context.Context, words string, most int) ([]any, error)
	Among       func(ctx context.Context, words string, teams []uuid.UUID, most int) ([]any, error)
}

// Repository looks things up. Where a method takes teams, nothing outside them is returned, and none means nothing.
type Repository interface {
	People(ctx context.Context, words string, most int) ([]Person, error)
	Members(ctx context.Context, words string, teams []uuid.UUID, most int) ([]Person, error)
	Teams(ctx context.Context, words string, most int) ([]Team, error)
	TeamsAmong(ctx context.Context, words string, teams []uuid.UUID, most int) ([]Team, error)
}

// Access answers what the caller may see.
type Access interface {
	Allowed(ctx context.Context, userID uuid.UUID, permission rbac.Permission) (bool, error)
	TeamsHolding(ctx context.Context, userID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error)
}

// Service searches for someone.
type Service struct {
	Repository Repository
	Access     Access
	Limiter    *ratelimit.Limiter
	// Kinds gives the other kinds of record there are to search.
	Kinds func() []Kind
}

// Find searches everything the user may see for the words.
func (s *Service) Find(ctx context.Context, userID uuid.UUID, words string) (Results, error) {
	words = strings.TrimSpace(words)
	if n := utf8.RuneCountInString(words); n < MinLength || n > MaxLength || !utf8.ValidString(words) || strings.ContainsRune(words, 0) {
		return Results{}, nil
	}
	allowed, wait, err := s.Limiter.Hit(ctx, limit, userID.String())
	if err != nil {
		return Results{}, err
	}
	if !allowed {
		return Results{}, httpx.TooMany(wait)
	}
	found := Results{More: map[string][]any{}}
	if found.People, _, err = look(ctx, s, userID, allPeople, members,
		func() ([]Person, error) { return s.Repository.People(ctx, words, Most) },
		func(teams []uuid.UUID) ([]Person, error) { return s.Repository.Members(ctx, words, teams, Most) }); err != nil {
		return Results{}, err
	}
	if found.Teams, found.AllTeams, err = look(ctx, s, userID, allTeams, ownTeams,
		func() ([]Team, error) { return s.Repository.Teams(ctx, words, Most) },
		func(teams []uuid.UUID) ([]Team, error) { return s.Repository.TeamsAmong(ctx, words, teams, Most) }); err != nil {
		return Results{}, err
	}
	for _, kind := range s.Kinds() {
		on, err := kind.On(ctx)
		if err != nil {
			return Results{}, err
		}
		if !on {
			continue
		}
		if found.More[kind.Key], _, err = look(ctx, s, userID, kind.All, kind.InTeam,
			func() ([]any, error) { return kind.Everywhere(ctx, words, Most) },
			func(teams []uuid.UUID) ([]any, error) { return kind.Among(ctx, words, teams, Most) }); err != nil {
			return Results{}, err
		}
	}
	return found, nil
}

// Keys names the other kinds there are, so that an answer lists each, if only as empty.
func (s *Service) Keys() []string {
	var out []string
	for _, kind := range s.Kinds() {
		out = append(out, kind.Key)
	}
	return out
}

// look searches the whole installation for someone who may see all of it, and otherwise only the teams in which they
// hold the team's permission.
func look[T any](ctx context.Context, s *Service, userID uuid.UUID, all, inTeam rbac.Permission,
	everywhere func() ([]T, error), among func([]uuid.UUID) ([]T, error)) ([]T, bool, error) {
	may, err := s.Access.Allowed(ctx, userID, all)
	if err != nil {
		return nil, false, err
	}
	if may {
		found, err := everywhere()
		return found, true, err
	}
	teams, err := s.Access.TeamsHolding(ctx, userID, inTeam)
	if err != nil || len(teams) == 0 {
		return nil, false, err
	}
	found, err := among(teams)
	return found, false, err
}
