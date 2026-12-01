// Package apikeys lets programs call the API. A key belongs to one team and carries the permissions chosen for it. It
// acts in the name of whoever made it, and may never do more than that person still can in that team: when they leave
// it, or lose a permission, so does the key.
package apikeys

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/integrations"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/programs"
	"starterkit/internal/shared/requestmeta"
)

// What guards a team's keys. No key can be given either: a key cannot make keys.
const (
	Read   rbac.Permission = "team:integrations.key.read"
	Update rbac.Permission = "team:integrations.key.update"
)

// readTeam is in every key: without it a key cannot so much as see which team it is for.
const readTeam rbac.Permission = "team:teams.team.read"

// teamPermissions are those of a team itself that a key may be given. Deleting or archiving a team, handing it on,
// changing its roles and managing keys and webhooks stay with people.
var teamPermissions = []rbac.Permission{
	readTeam, "team:teams.team.update",
	"team:members.member.read", "team:members.member.create", "team:members.member.invite", "team:members.member.update",
	"team:members.member.remove",
	"team:authorization.role.read",
}

// teamAddresses are those of a team itself that a program with a key may call, as "METHOD pattern".
var teamAddresses = []string{
	"GET /api/v1/teams/{teamId}",
	"PATCH /api/v1/teams/{teamId}",
	"GET /api/v1/teams/{teamId}/members",
	"POST /api/v1/teams/{teamId}/members",
	"GET /api/v1/teams/{teamId}/members/{memberId}",
	"PATCH /api/v1/teams/{teamId}/members/{memberId}",
	"DELETE /api/v1/teams/{teamId}/members/{memberId}",
	"POST /api/v1/teams/{teamId}/members/{memberId}/suspend",
	"POST /api/v1/teams/{teamId}/members/{memberId}/reactivate",
	"GET /api/v1/teams/{teamId}/invitations",
	"POST /api/v1/teams/{teamId}/invitations",
	"POST /api/v1/teams/{teamId}/invitations/{invitationId}/resend",
	"DELETE /api/v1/teams/{teamId}/invitations/{invitationId}",
	"GET /api/v1/teams/{teamId}/roles",
}

// Grantable are the permissions a key may be given: a team's own, and those the application's other parts open.
func Grantable(more programs.Offered) []rbac.Permission {
	out := slices.Clone(teamPermissions)
	for _, p := range more.Permissions {
		out = append(out, rbac.Permission(p))
	}
	return out
}

// Reachable are the addresses a program with a key may call. Every other address refuses a key, whatever it holds: an
// address added to the application is closed to keys until it is listed, here or by the part that adds it.
func Reachable(more programs.Offered) map[string]bool {
	out := map[string]bool{}
	for _, address := range slices.Concat(teamAddresses, more.Addresses) {
		out[address] = true
	}
	return out
}

// Limits on keys.
const (
	MaxName = 80
	// MaxLive is how many keys that still work a team may have.
	MaxLive = 20
	MaxDays = 365
	MaxRate = 1000
	// DefaultRate is how many requests a minute a key is allowed unless told otherwise.
	DefaultRate = 120
)

// Prefix begins every key, so that one is known for what it is wherever it turns up.
const Prefix = "sk_"

// shownLength is how much of a key is kept to tell keys apart.
const shownLength = len(Prefix) + 6

// failures limits keys that are not recognised, by caller.
var failures = ratelimit.Rule{Name: "api_key_failures", Max: 30, Window: time.Minute}

// Key is what is known of a key. The key itself is shown once, when it is made.
type Key struct {
	ID            uuid.UUID
	TeamID        uuid.UUID
	Name          string
	Prefix        string
	Permissions   []string
	RatePerMinute int
	CreatedBy     uuid.UUID
	CreatedByName string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	LastUsedAt    *time.Time
	RevokedAt     *time.Time
}

// Status is whether a key works.
type Status string

const (
	Active  Status = "active"
	Revoked Status = "revoked"
	Expired Status = "expired"
	// Stopped means whoever made it can do none of what it may.
	Stopped Status = "stopped"
)

// ErrNotFound means there is no such key.
var ErrNotFound = errors.New("no such API key")

// Repository stores keys. Keys of a deleted team are not found.
type Repository interface {
	Insert(ctx context.Context, key Key, hash []byte) error
	// ByHash returns ErrNotFound.
	ByHash(context.Context, []byte) (Key, error)
	// List returns a team's keys, the newest first, up to limit.
	List(ctx context.Context, teamID uuid.UUID, limit int) ([]Key, error)
	// Live counts those neither revoked nor expired.
	Live(context.Context, uuid.UUID) (int, error)
	// Revoke reports whether there was such a key still to revoke.
	Revoke(ctx context.Context, teamID, id, by uuid.UUID) (bool, error)
	// Touch notes that a key was used, at most once a minute.
	Touch(context.Context, uuid.UUID) error
}

// Teams holds a team still while it is changed.
type Teams interface {
	Hold(context.Context, uuid.UUID) error
}

// Access says what people may do in a team.
type Access interface {
	// TeamPermissions returns rbac.ErrNotMember for someone who is not an active member.
	TeamPermissions(ctx context.Context, userID, teamID uuid.UUID) ([]rbac.Permission, error)
	// TeamHolders returns the active members who hold a permission, whether or not the team is archived.
	TeamHolders(ctx context.Context, teamID uuid.UUID, permission rbac.Permission) ([]uuid.UUID, error)
}

// Catalogue says what the permissions of a team mean.
type Catalogue interface {
	TeamCatalogue(context.Context) ([]rbac.CatalogueEntry, error)
}

// Plans limits how many a team may have.
type Plans interface {
	// Room refuses one more of something to a team that has `have` of it and may have no more.
	Room(ctx context.Context, teamID uuid.UUID, what string, have int) error
	// CountRequest counts a request made with a team's key, and refuses it where the plan has none left.
	CountRequest(ctx context.Context, teamID uuid.UUID) error
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Switch says whether integrations are switched on.
type Switch interface {
	Enabled(ctx context.Context, key string) (bool, error)
}

// Service holds the rules for keys.
type Service struct {
	// Offered is what the application's other parts let a key do.
	Offered    programs.Offered
	TX         database.Transactor
	Repository Repository
	Teams      Teams
	Access     Access
	Catalogue  Catalogue
	Plans      Plans
	Auditor    Auditor
	Limiter    *ratelimit.Limiter
	Features   Switch
}

// New is a key as someone wants it.
type New struct {
	Name        string
	Permissions []string
	// ExpiresInDays is how long it works, from 1 to 365 days.
	ExpiresInDays int
	// RatePerMinute is how many requests a minute it may make; 0 for the usual.
	RatePerMinute int
}

// usable are the permissions of a key that its maker holds now.
func usable(key []string, held []rbac.Permission) []string {
	var out []string
	for _, p := range key {
		if slices.Contains(held, rbac.Permission(p)) {
			out = append(out, p)
		}
	}
	return out
}

// Create makes a key and returns it, the only time it can be seen.
func (s *Service) Create(ctx context.Context, teamID uuid.UUID, input New) (string, error) {
	who, ok := principal.From(ctx)
	if !ok || who.Key != nil {
		return "", httpx.Forbidden()
	}
	problems := map[string]string{}
	name := strings.Join(strings.Fields(input.Name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxName {
		problems["name"] = "Enter a name of at most 80 characters."
	}
	if input.ExpiresInDays < 1 || input.ExpiresInDays > MaxDays {
		problems["expiresInDays"] = "Choose from 1 to 365 days."
	}
	rate := input.RatePerMinute
	if rate == 0 {
		rate = DefaultRate
	}
	if rate < 1 || rate > MaxRate {
		problems["ratePerMinute"] = "Choose from 1 to 1,000 requests a minute."
	}
	secret, err := secrets.NewToken()
	if err != nil {
		return "", err
	}
	secret = Prefix + secret
	err = s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Teams.Hold(ctx, teamID); err != nil {
			return err
		}
		held, err := s.Access.TeamPermissions(ctx, who.UserID, teamID)
		if errors.Is(err, rbac.ErrNotMember) {
			return httpx.NotFound()
		}
		if err != nil {
			return err
		}
		if !slices.Contains(held, Update) {
			return httpx.Forbidden()
		}
		wanted := []string{string(readTeam)}
		for _, p := range input.Permissions {
			switch {
			case !slices.Contains(Grantable(s.Offered), rbac.Permission(p)):
				problems["permissions"] = "A key cannot be given one of these."
			case !slices.Contains(held, rbac.Permission(p)):
				problems["permissions"] = "You can give a key only what you can do yourself."
			case !slices.Contains(wanted, p):
				wanted = append(wanted, p)
			}
		}
		if len(problems) > 0 {
			return httpx.Invalid(problems)
		}
		slices.Sort(wanted)
		live, err := s.Repository.Live(ctx, teamID)
		if err != nil {
			return err
		}
		if live >= MaxLive {
			return httpx.Conflict("This team has as many keys as it can. Revoke one first.")
		}
		if err := s.Plans.Room(ctx, teamID, "apiKeys", live); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		now := time.Now()
		key := Key{
			ID: id, TeamID: teamID, Name: name, Prefix: secret[:shownLength], Permissions: wanted, RatePerMinute: rate,
			CreatedBy: who.UserID, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, input.ExpiresInDays),
		}
		if err := s.Repository.Insert(ctx, key, secrets.HashToken(secret)); err != nil {
			return err
		}
		return s.record(ctx, "integration.key_created", key.TeamID, key.ID, map[string]any{"name": name, "permissions": wanted})
	})
	if err != nil {
		return "", err
	}
	return secret, nil
}

func (s *Service) record(ctx context.Context, action string, teamID, keyID uuid.UUID, metadata map[string]any) error {
	return s.Auditor.Record(ctx, audit.Entry{
		Category: audit.Team, Action: action, TargetType: "api_key", TargetID: &keyID, TeamID: &teamID, Metadata: metadata,
	})
}

// Listed is a key with whether it works.
type Listed struct {
	Key
	Status Status
}

// List returns a team's keys, those revoked or expired included.
func (s *Service) List(ctx context.Context, teamID uuid.UUID) ([]Listed, error) {
	keys, err := s.Repository.List(ctx, teamID, 100)
	if err != nil {
		return nil, err
	}
	held := map[uuid.UUID][]rbac.Permission{}
	out := make([]Listed, len(keys))
	for i, key := range keys {
		out[i] = Listed{Key: key, Status: Active}
		switch {
		case key.RevokedAt != nil:
			out[i].Status = Revoked
		case !time.Now().Before(key.ExpiresAt):
			out[i].Status = Expired
		default:
			theirs, asked := held[key.CreatedBy]
			if !asked {
				theirs, err = s.Access.TeamPermissions(ctx, key.CreatedBy, teamID)
				if err != nil && !errors.Is(err, rbac.ErrNotMember) {
					return nil, err
				}
				held[key.CreatedBy] = theirs
			}
			if len(usable(key.Permissions, theirs)) == 0 {
				out[i].Status = Stopped
			}
		}
	}
	return out, nil
}

// Revoke ends a key at once. Whoever may make keys may end them, also while the team is archived: a key that has got
// out must always be stoppable.
func (s *Service) Revoke(ctx context.Context, teamID, id uuid.UUID) error {
	who, ok := principal.From(ctx)
	if !ok || who.Key != nil {
		return httpx.Forbidden()
	}
	return s.TX.InTx(ctx, func(ctx context.Context) error {
		if err := s.Teams.Hold(ctx, teamID); err != nil {
			return err
		}
		holders, err := s.Access.TeamHolders(ctx, teamID, Update)
		if err != nil {
			return err
		}
		if !slices.Contains(holders, who.UserID) {
			return httpx.Forbidden()
		}
		revoked, err := s.Repository.Revoke(ctx, teamID, id, who.UserID)
		if err != nil {
			return err
		}
		if !revoked {
			return httpx.NotFound()
		}
		return s.record(ctx, "integration.key_revoked", teamID, id, nil)
	})
}

// FromRequest returns the key a request carries, or "" if it carries none: the Authorization header, as
// "Bearer sk_…".
func FromRequest(r *http.Request) string {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	if token = strings.TrimSpace(token); strings.HasPrefix(token, Prefix) {
		return token
	}
	return ""
}

var errInvalid = httpx.New(http.StatusUnauthorized, httpx.CodeUnauthorized, "This API key is not valid.")

// Authenticate says who a request with a key acts as, and counts it against the key's limit. Every reason a key does
// not work is answered alike.
func (s *Service) Authenticate(ctx context.Context, token string) (principal.Principal, error) {
	none := principal.Principal{}
	caller := requestmeta.From(ctx).IP.String()
	if reached, wait, err := s.Limiter.Reached(ctx, failures, caller); err != nil {
		return none, err
	} else if reached {
		return none, httpx.TooMany(wait)
	}
	refuse := func() (principal.Principal, error) {
		if _, _, err := s.Limiter.Hit(ctx, failures, caller); err != nil {
			return none, err
		}
		return none, errInvalid
	}
	key, err := s.Repository.ByHash(ctx, secrets.HashToken(token))
	if errors.Is(err, ErrNotFound) {
		return refuse()
	}
	if err != nil {
		return none, err
	}
	if key.RevokedAt != nil || !time.Now().Before(key.ExpiresAt) {
		return refuse()
	}
	held, err := s.Access.TeamPermissions(ctx, key.CreatedBy, key.TeamID)
	if errors.Is(err, rbac.ErrNotMember) {
		return refuse()
	}
	if err != nil {
		return none, err
	}
	permissions := usable(key.Permissions, held)
	if len(permissions) == 0 {
		return refuse()
	}
	on, err := s.Features.Enabled(ctx, integrations.Flag)
	if err != nil {
		return none, err
	}
	if !on {
		return none, features.Off()
	}
	rule := ratelimit.Rule{Name: "api_key", Max: key.RatePerMinute, Window: time.Minute}
	allowed, wait, err := s.Limiter.Hit(ctx, rule, key.ID.String())
	if err != nil {
		return none, err
	}
	if !allowed {
		return none, httpx.TooMany(wait)
	}
	if err := s.Plans.CountRequest(ctx, key.TeamID); err != nil {
		return none, err
	}
	if err := s.Repository.Touch(ctx, key.ID); err != nil {
		return none, err
	}
	return principal.Principal{
		UserID: key.CreatedBy,
		Key:    &principal.Key{ID: key.ID, Name: key.Name, TeamID: key.TeamID, Permissions: permissions},
	}, nil
}

// Only lets a request made with a key through to the addresses a key may call. It goes after authentication.
func Only(responder httpx.Responder, pattern func(*http.Request) string, open map[string]bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if who, ok := principal.From(r.Context()); ok && who.Key != nil && !open[r.Method+" "+pattern(r)] {
				responder.Fail(w, r, httpx.New(http.StatusForbidden, httpx.CodeForbidden, "An API key cannot be used for this."))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
