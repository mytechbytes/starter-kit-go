// Package module is what an optional part of the application is to the core (docs/MODULES.md): what it brings,
// and what the core offers it to be made from. The core knows these places only, never a module by name.
package module

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/admin"
	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/auth"
	"starterkit/internal/modules/features"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/translations"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/broadcast"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/metrics"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/shared/programs"
)

// Module describes one optional part. Everything but its name may be left out.
type Module struct {
	// Name is also what its folder, its migrations and the screens' folder for it are called.
	Name string
	// Migrations are its tables, with a history of their own.
	Migrations fs.FS
	// Words are its translations, in files named like the core's: platform.language.json.
	Words fs.FS
	// OpenAPI is its part of the description of the HTTP interface: its tags, paths and shared shapes.
	OpenAPI []byte
	// Activity says what the actions it records were, in words, by action.
	Activity map[string]string
	// Group is the heading its permissions are listed under; its name where it gives none.
	Group string
	// Flags are the features of its own that administrators switch.
	Flags []features.Definition
	// Programs is what it opens to programs outside: records they can be told of, addresses a team's key may call.
	Programs programs.Offered
	// AuditCategories are those of its own that records of what was done are filed under.
	AuditCategories []string
	// TargetNames say how the audit log names what an action was done to, by the target's type: a query of the database
	// that gives the name of the row whose identifier is a.target_id. Written in the program, never made from input.
	TargetNames map[string]string
	// TeamPlan is such a query too, giving the name of the plan that the team t.id is on.
	TeamPlan string
	// Reencrypt names what it stores encrypted, so that it can be put under a new key without the program running.
	Reencrypt func(*database.DB, secrets.Box) []Resealing
	// Make builds it on what the core offers.
	Make func(Core) (Parts, error)
}

// Resealing is one kind of thing stored encrypted.
type Resealing struct {
	Name   string
	Reseal func(context.Context) (secrets.Resealed, error)
}

// Core is what a module is made from.
type Core struct {
	DB         *database.DB
	Audit      *audit.Recorder
	Authorizer *rbac.Authorizer
	Roles      *rbac.RoleAdmin
	Languages  *translations.Service
	// Changes tells every instance that something another keeps in memory is out of date.
	Changes  *broadcast.Bus
	Limiter  *ratelimit.Limiter
	Features *features.Service
	Users    *users.Service
	// ProfileFields are what the installation asks of people's profiles.
	ProfileFields users.ProfileFields
	Factors       *security.Factors
	Auth          *auth.Service
	Teams         *teams.Service
	// TeamCatalogue lists every permission a team's roles can give.
	TeamCatalogue interface {
		TeamCatalogue(context.Context) ([]rbac.CatalogueEntry, error)
	}
	// Plans say how much a team may have.
	Plans   Plans
	Box     secrets.Box
	Config  config.Config
	Logger  *slog.Logger
	Metrics *metrics.Metrics
	// Notifier tells people things, and Readers says what language each of them reads.
	Notifier *notifications.Notifier
	Readers  notifications.Languages
	// Workspace is what the installation is set to.
	Workspace *admin.Settings
	// Usage says how much a team has of what can be limited.
	Usage func(ctx context.Context, teamID uuid.UUID) (Usage, error)
	// Programs is everything the installed modules open to programs outside.
	Programs programs.Offered
	// Added is what every module adds, once all are made: ask it while serving, not while being made.
	Added func() []Parts
}

// Usage is how much a team has.
type Usage struct {
	// Seats are its members and those invited; OwnRoles the roles it made; Bytes what its files take.
	Seats, OwnRoles int
	Bytes           int64
	// Counts are what modules keep, by the limit's name.
	Counts map[string]int
}

// Plans limit what a team may have. Without a module that keeps plans, nothing is limited.
type Plans interface {
	// Room refuses one more of something to a team that has `have` of it and may have no more.
	Room(ctx context.Context, teamID uuid.UUID, what string, have int) error
	// CountRequest counts a request made with a team's key, and refuses it where the plan has none left.
	CountRequest(ctx context.Context, teamID uuid.UUID) error
}

// PlanKeeper is a module that keeps plans: it limits teams, hears of those that end, and says which plan a team is on.
type PlanKeeper interface {
	Plans
	// StorageRoom refuses files that would come to more bytes than the team's plan allows.
	StorageRoom(ctx context.Context, teamID uuid.UUID, bytes int64) error
	// TeamEnded runs in the transaction that archives or deletes the team.
	TeamEnded(ctx context.Context, teamID uuid.UUID) error
	features.TeamPlans
}

// Parts are what a module adds to the running application.
type Parts struct {
	// Open adds its addresses under /api/v1 that anyone may call.
	Open func(chi.Router, Routing)
	// Routes adds those under /api/v1 behind the sign-in: each says what it asks of the caller.
	Routes func(chi.Router, Routing)
	// CrossSite adds the addresses another's system posts to from its own site, which are therefore outside the check
	// against other sites' requests.
	CrossSite func(chi.Router, Routing)
	// Gate stands before every address behind the sign-in, after it is known who is calling.
	Gate func(httpx.Responder) func(http.Handler) http.Handler
	// Export is what it keeps about a person, for the copy they can download.
	Export []users.Section
	// Authenticate recognises callers of its own kind, leaving the rest to others.
	Authenticate func(others auth.Authenticator) auth.Authenticator
	// Admit stands just after it is known who is calling, and refuses its own kind of caller what is not for them.
	// route says which of the program's addresses a request matched.
	Admit func(responder httpx.Responder, route func(*http.Request) string) func(http.Handler) http.Handler
	// Credential reports a request that brings proof of its own, which no browser adds by itself: the check against
	// other sites' requests is left out for it.
	Credential func(*http.Request) bool
	// Jobs are what the worker does for it, again and again.
	Jobs []Job
	// Prune removes its records that have been kept long enough.
	Prune []Pruning
	// Counts say how much a team has of what a plan can limit, by the limit's name.
	Counts map[string]func(ctx context.Context, teamID uuid.UUID) (int, error)
	// Plans is given by the module that keeps plans. There is one at most.
	Plans PlanKeeper
	// Figures are its parts of the administrators' dashboard.
	Figures []admin.Figure
	// Searches are the kinds of record search finds besides people and teams.
	Searches []Search
	// Sample adds its sample records, for a place to try things out. Running it again does nothing twice.
	Sample func(context.Context, Sample) error
}

// Search is one kind of record that can be searched for. Who may find what is decided by search itself, from the two
// permissions.
type Search struct {
	// Key names the list in the answer.
	Key string
	// All lets one find every record of the kind, InTeam those of the teams where one holds it.
	All, InTeam rbac.Permission
	// On says whether there is anything to find just now.
	On func(context.Context) (bool, error)
	// Everywhere looks through every record. Among returns nothing outside the teams, and none means nothing.
	Everywhere func(ctx context.Context, words string, most int) ([]any, error)
	Among      func(ctx context.Context, words string, teams []uuid.UUID, most int) ([]any, error)
}

// Sample is what sample records hang on: who records them, and the first sample team.
type Sample struct {
	DB            *database.DB
	Administrator uuid.UUID
	Team          uuid.UUID
	// TeamInUse is false for a team that has been archived.
	TeamInUse bool
}

// Job is something the worker does every so often.
type Job struct {
	// Name is what it is counted under; Failure begins the log line where it fails.
	Name, Failure string
	Every         time.Duration
	Run           func(context.Context) error
}

// Pruning removes records of one kind that are older than they are kept.
type Pruning struct {
	Name   string
	Keep   time.Duration
	Remove func(ctx context.Context, before time.Time) (int64, error)
}

// Routing is what addresses are guarded and answered with.
type Routing struct {
	Responder httpx.Responder
	Guard     rbac.Guard
	// WhileOn lets addresses be reached only while a feature is switched on.
	WhileOn func(feature string) func(http.Handler) http.Handler
}
