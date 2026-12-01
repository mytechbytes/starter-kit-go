// Package app connects the modules to each other and to the network. It is the only place that knows them all.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"starterkit/api"
	"starterkit/internal/installed"
	"starterkit/internal/module"
	"starterkit/internal/modules/admin"
	adminpg "starterkit/internal/modules/admin/postgres"
	"starterkit/internal/modules/audit"
	auditpg "starterkit/internal/modules/audit/postgres"
	"starterkit/internal/modules/auth"
	authpg "starterkit/internal/modules/auth/postgres"
	"starterkit/internal/modules/features"
	featurespg "starterkit/internal/modules/features/postgres"
	"starterkit/internal/modules/files"
	filespg "starterkit/internal/modules/files/postgres"
	"starterkit/internal/modules/notifications"
	notificationspg "starterkit/internal/modules/notifications/postgres"
	"starterkit/internal/modules/rbac"
	rbacpg "starterkit/internal/modules/rbac/postgres"
	"starterkit/internal/modules/security"
	securitypg "starterkit/internal/modules/security/postgres"
	"starterkit/internal/modules/teams"
	teamspg "starterkit/internal/modules/teams/postgres"
	"starterkit/internal/modules/translations"
	translationspg "starterkit/internal/modules/translations/postgres"
	"starterkit/internal/modules/users"
	userspg "starterkit/internal/modules/users/postgres"
	"starterkit/internal/platform/broadcast"
	"starterkit/internal/platform/captcha"
	"starterkit/internal/platform/config"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/mail"
	"starterkit/internal/platform/metrics"
	"starterkit/internal/platform/passkey"
	"starterkit/internal/platform/push"
	"starterkit/internal/platform/ratelimit"
	"starterkit/internal/platform/report"
	"starterkit/internal/platform/secrets"
	"starterkit/internal/platform/sms"
	"starterkit/internal/platform/storage"
	"starterkit/internal/platform/tracing"
	"starterkit/internal/shared/programs"
)

// Infrastructure is what the modules stand on: the databases, and the ways to the outside.
type Infrastructure struct {
	Config config.Config
	Logger *slog.Logger
	DB     *database.DB
	Redis  *redis.Client
	Queue  notifications.Queue
	Mail   mail.Sender
	SMS    sms.Sender // nil if text messages are switched off
	// Push sends notifications to browsers; nil if that is not set up.
	Push push.Sender
	// Storage keeps uploaded files.
	Storage storage.Store
	// Providers are the identity providers people may use.
	Providers []auth.Provider
	// Metrics counts what the application does; nil to count nothing.
	Metrics *metrics.Metrics
	// Reporter takes faults to an error tracking service; nil for none.
	Reporter report.Reporter
	// Tracer follows requests and jobs; nil to follow none.
	Tracer *tracing.Tracer
}

// Modules are the application's services, ready to use.
type Modules struct {
	Audit      *audit.Recorder
	Auth       *auth.Service
	Authorizer *rbac.Authorizer
	Center     *notifications.Center
	Editor     notifications.Editor
	Hub        *notifications.Hub
	Notifier   *notifications.Notifier
	Cookies    security.Cookies
	Dispatcher notifications.Dispatcher
	Factors    *security.Factors
	Files      *files.Service
	Passwords  *auth.Passwords
	Sessions   *security.Service
	Settings   *admin.Settings
	TeamRoles  *rbac.TeamRoleService
	Teams      *teams.Service
	Users      *users.Service
	// Translations are the languages and the wording in each.
	Translations *translations.Service
	// Redis is what the server and the worker tell each other things through.
	Redis *redis.Client
	// Changes tells every instance that something another keeps in memory is out of date. Run it to hear.
	Changes *broadcast.Bus
	// What administration is made of.
	Configuration *admin.Configuration
	People        *admin.People
	Reader        admin.Reader
	RoleAdmin     *rbac.RoleAdmin
	// Metrics, Reporter and Tracer are how the application is watched. Reporter is never nil.
	Metrics  *metrics.Metrics
	Reporter report.Reporter
	Tracer   *tracing.Tracer
	// Features are what administrators have switched on and off.
	Features *features.Service
	// Installed are the optional modules this program is built with, and Added what each of them adds.
	Installed []string
	Added     []module.Parts
	// Activity says what modules' recorded actions were, Groups the headings of their permissions, and Document
	// describes the whole HTTP interface.
	Activity []map[string]string
	Groups   map[string]string
	Document []byte
	// Categories are the kinds of record in the audit log that modules add.
	Categories []string
	// RoleStore is where roles are kept.
	RoleStore admin.TeamRoleLister
	// RoleNews tells the holders of an edited role; the worker sends it.
	RoleNews admin.RoleNews
}

// fileAccess says who may see files. A person's: that person, those in a team with them, and those who may see users.
// A team's: its members, and those who may see teams.
type fileAccess struct {
	teams      teamSharing
	authorizer *rbac.Authorizer
}

type teamSharing interface {
	ShareTeam(ctx context.Context, first, second uuid.UUID) (bool, error)
}

// MaySeeFilesOf implements files.Access.
func (a fileAccess) MaySeeFilesOf(ctx context.Context, viewer, owner uuid.UUID) (bool, error) {
	shared, err := a.teams.ShareTeam(ctx, viewer, owner)
	if err != nil || shared {
		return shared, err
	}
	return a.authorizer.Allowed(ctx, viewer, "platform:users.user.read")
}

// MaySeeTeamFiles implements files.Access.
func (a fileAccess) MaySeeTeamFiles(ctx context.Context, viewer, team uuid.UUID) (bool, error) {
	held, err := a.authorizer.TeamPermissions(ctx, viewer, team)
	switch {
	case err == nil:
		return rbac.NewSet(held).Has(teams.ReadTeam), nil
	case !errors.Is(err, rbac.ErrNotMember):
		return false, err
	}
	return a.authorizer.Allowed(ctx, viewer, "platform:teams.team.read")
}

// recipients tells notifications who a person is and how to reach them.
type recipients struct{ users *users.Service }

// Recipient implements notifications.Directory.
func (d recipients) Recipient(ctx context.Context, id uuid.UUID) (notifications.Recipient, bool, error) {
	account, err := d.users.Get(ctx, id)
	if errors.Is(err, users.ErrNotFound) {
		return notifications.Recipient{}, false, nil
	}
	if err != nil {
		return notifications.Recipient{}, false, err
	}
	// A number on an account has been shown to be its owner's.
	return notifications.Recipient{Name: account.DisplayName, Email: account.Email, Phone: account.Phone}, true, nil
}

// usage says how much a team has of what can be limited.
type usage struct {
	teams teams.Repository
	roles rbac.TeamRoleStore
	files *files.Service
	// added are the counts modules keep, by the limit's name.
	added map[string]func(context.Context, uuid.UUID) (int, error)
}

func (u *usage) of(ctx context.Context, teamID uuid.UUID) (module.Usage, error) {
	members, invited, err := u.teams.Seats(ctx, teamID, "")
	if err != nil {
		return module.Usage{}, err
	}
	defined, err := u.roles.TeamRoleDefinitions(ctx, teamID)
	if err != nil {
		return module.Usage{}, err
	}
	out := module.Usage{Seats: members + invited, Counts: map[string]int{}}
	for _, role := range defined {
		if !role.Shared() {
			out.OwnRoles++
		}
	}
	if out.Bytes, err = u.files.TeamBytes(ctx, teamID, nil); err != nil {
		return module.Usage{}, err
	}
	for what, count := range u.added {
		if out.Counts[what], err = count(ctx, teamID); err != nil {
			return module.Usage{}, err
		}
	}
	return out, nil
}

// limits asks the module that keeps plans, and limits nothing where none does. It is told which once the modules are
// made, which is after everything that asks it.
type limits struct{ keeper module.PlanKeeper }

// Room implements teams.Plans, rbac.Plans and module.Plans.
func (l *limits) Room(ctx context.Context, teamID uuid.UUID, what string, have int) error {
	if l.keeper == nil {
		return nil
	}
	return l.keeper.Room(ctx, teamID, what, have)
}

// StorageRoom implements teams.Plans.
func (l *limits) StorageRoom(ctx context.Context, teamID uuid.UUID, bytes int64) error {
	if l.keeper == nil {
		return nil
	}
	return l.keeper.StorageRoom(ctx, teamID, bytes)
}

// CountRequest implements module.Plans.
func (l *limits) CountRequest(ctx context.Context, teamID uuid.UUID) error {
	if l.keeper == nil {
		return nil
	}
	return l.keeper.CountRequest(ctx, teamID)
}

// TeamEnded implements teams.Billing.
func (l *limits) TeamEnded(ctx context.Context, teamID uuid.UUID) error {
	if l.keeper == nil {
		return nil
	}
	return l.keeper.TeamEnded(ctx, teamID)
}

// NewModules builds the services.
func NewModules(in Infrastructure) (Modules, error) {
	if in.Reporter == nil {
		in.Reporter = report.None{}
	}
	box, err := secrets.NewBox(in.Config.EncryptionKey, in.Config.OtherKeys...)
	if err != nil {
		return Modules{}, err
	}
	key := func(purpose string) []byte {
		derived, derr := secrets.Derive(in.Config.AuthSecret, purpose)
		if derr != nil {
			err = fmt.Errorf("derive %s key: %w", purpose, derr)
		}
		return derived
	}
	signing, hashing, recovery := key("access-token"), key("identifiers"), key("recovery-codes")
	if err != nil {
		return Modules{}, err
	}
	mac := secrets.NewMAC(hashing)
	db := in.DB

	recorder := audit.NewRecorder(auditpg.NewRepository(db))
	roles := rbacpg.NewRepository(db)
	authorizer := rbac.NewAuthorizer(roles)
	settings := admin.NewSettings(adminpg.NewRepository(db))
	teamRepository := teamspg.NewRepository(db)
	fileService := &files.Service{
		Repository: filespg.NewRepository(db), Store: in.Storage, Logger: in.Logger,
		Access: fileAccess{teams: teamRepository, authorizer: authorizer},
	}
	wordings, err := translations.NewService(db, translationspg.NewRepository(db), recorder, installed.Words()...)
	if err != nil {
		return Modules{}, fmt.Errorf("wording: %w", err)
	}
	flags := features.NewService(db, featurespg.NewRepository(db), recorder)
	changes := broadcast.New(in.Redis, in.Logger)
	userService := users.NewService(db, userspg.NewRepository(db), recorder, fileService, wordings)
	authRepository := authpg.NewRepository(db)
	passwords := auth.NewPasswords(db, authRepository, recorder)

	deliveries := notificationspg.NewRepository(db)
	wording := notificationspg.Templates{Repository: deliveries}
	templates := notifications.Templates{Repository: wording, Logger: in.Logger}
	languages := readers{users: userService, wordings: wordings}
	outbox := notifications.NewOutbox(deliveries, in.Queue, box, settings, templates, languages, in.Logger)
	hub := notifications.NewHub(in.Redis, in.Logger)
	inbox := notificationspg.Inbox{Repository: deliveries}
	directory := recipients{users: userService}
	// Text messages go to people only where there is a way to send them.
	texts := in.SMS != nil
	devices := &notifications.Devices{TX: db, Store: notificationspg.Browsers{Repository: deliveries}, Box: box, Hash: mac}
	if in.Push != nil {
		devices.PublicKey, devices.Insecure = in.Push.PublicKey(), in.Config.Push != nil && in.Config.Push.AllowPrivate
	}
	notifier := &notifications.Notifier{
		Devices: devices,
		TX:      db, Inbox: inbox, Directory: directory, Templates: templates, Languages: languages, Outbox: outbox, Publisher: hub, Name: settings,
		AppOrigin: in.Config.AppOrigin, Texts: texts,
	}
	center := &notifications.Center{TX: db, Inbox: inbox, Directory: directory, Publisher: hub, Texts: texts, Devices: devices}
	editor := notifications.Editor{TX: db, Repository: wording, Name: settings, Auditor: recorder, Languages: languages}
	limiter := ratelimit.New(in.Redis)
	// What a plan can limit is counted by those who keep it, and the limits are the plan keeper's: both are known once
	// the modules are made, further down.
	counted, limited := &usage{}, &limits{}
	teamService := teams.NewService(teams.Options{
		Billing: limited, Plans: limited,
		TX: db, Repository: teamRepository, Roles: authorizer, Defaults: settings, Accounts: userService, Messages: notifier,
		Files: fileService, Limiter: limiter, Auditor: recorder, AppOrigin: in.Config.AppOrigin,
	})
	teamRoles := &rbac.TeamRoleService{TX: db, Store: roles, Authorizer: authorizer, Teams: teamService, Plans: limited, Auditor: recorder}

	securityRepository := securitypg.NewRepository(db)
	factors := &security.Factors{
		TX: db, Repository: securityRepository, Setups: security.RedisSetups{Client: in.Redis}, Box: box,
		MAC: secrets.NewMAC(recovery), Auditor: recorder,
	}
	sessions := &security.Service{
		TX: db, Repository: securityRepository, Revocations: security.RedisRevocations{Client: in.Redis},
		Accounts: userService, Policy: settings, Auditor: recorder, Alerts: notifier, Signer: security.Signer{Key: signing},
		Identifiers: mac, Logger: in.Logger,
	}
	// Passkeys need the application to be reached by a host name; without one they are not offered.
	var passkeys auth.PasskeyCeremonies
	if made, err := passkey.New(in.Config.AppOrigin); err != nil {
		in.Logger.Warn("passkeys are not offered", "error", err.Error())
	} else {
		passkeys = made
	}
	var humanCheck captcha.Verifier
	siteKey := ""
	if widget := in.Config.Turnstile; widget != nil {
		options := captcha.Options{URL: widget.VerifyURL, Secret: widget.Secret}
		// Answers given on another site's page are not ours. Cloudflare's test keys name no real host.
		if origin, err := url.Parse(in.Config.AppOrigin); err == nil && in.Config.IsProduction() {
			options.Host = origin.Hostname()
		}
		humanCheck, siteKey = captcha.New(options), widget.SiteKey
	}
	authService := auth.NewService(auth.Options{
		Passkeys: passkeys, Captcha: humanCheck, CaptchaSiteKey: siteKey,
		TX: db, Repository: authRepository, Accounts: userService, Passwords: passwords, Roles: authorizer,
		Teams: teamService, Settings: settings, Languages: wordings, Sessions: sessions, Factors: factors, Messages: notifier, Auditor: recorder,
		Limiter: limiter, Codes: auth.RedisCodes{Client: in.Redis}, Pending: auth.RedisPending{Client: in.Redis},
		Features: flags, Providers: in.Providers, SMS: in.Config.SMS, AppOrigin: in.Config.AppOrigin, MAC: mac, Logger: in.Logger,
	})
	reader := adminpg.NewRepository(db)
	roleAdmin := &rbac.RoleAdmin{TX: db, Store: roles, Authorizer: authorizer, Defaults: settings, Auditor: recorder}
	people := &admin.People{
		TX: db, Accounts: userService, Access: authorizer, Roles: roleAdmin, Credentials: authService, Sessions: sessions,
		SecondStep: factors, Teams: teamService, Notices: notifier, Defaults: settings, Auditor: recorder, Reader: reader,
	}
	// What is kept in memory, by every instance alike.
	for topic, cache := range map[string]interface {
		OnChange(func(context.Context))
		Forget()
	}{"features": flags, "wording": wordings} {
		cache.OnChange(func(ctx context.Context) { changes.Say(ctx, topic) })
		changes.On(topic, cache.Forget)
	}
	*counted = usage{
		teams: teamRepository, roles: roles, files: fileService,
		added: map[string]func(context.Context, uuid.UUID) (int, error){},
	}
	// A view of someone's account asks administration, at each request, whether it may go on.
	sessions.Supporters = people
	// What the optional modules add, each made from what the core offers.
	core := module.Core{
		DB: db, Audit: recorder, Authorizer: authorizer, Roles: roleAdmin, Languages: wordings, Changes: changes,
		Limiter: limiter, Features: flags, Users: userService, ProfileFields: settings, Factors: factors, Auth: authService,
		Teams: teamService, TeamCatalogue: roles, Plans: limited, Box: box, Config: in.Config, Logger: in.Logger,
		Metrics: in.Metrics, Notifier: notifier, Readers: languages, Workspace: settings, Usage: counted.of,
	}
	var added []module.Parts
	core.Added = func() []module.Parts { return added }
	var activity []map[string]string
	var categories []string
	var offered []programs.Offered
	groups, targets, teamPlan := map[string]string{}, map[string]string{}, ""
	var descriptions [][]byte
	installing := installed.Modules()
	for _, m := range installing {
		offered = append(offered, m.Programs)
	}
	core.Programs = programs.Join(offered...)
	for _, m := range installing {
		if m.Activity != nil {
			activity = append(activity, m.Activity)
		}
		descriptions = append(descriptions, m.OpenAPI)
		flags.Define(m.Flags...)
		categories = append(categories, m.AuditCategories...)
		maps.Copy(targets, m.TargetNames)
		if m.TeamPlan != "" {
			teamPlan = m.TeamPlan
		}
		if m.Group != "" {
			groups[m.Name] = m.Group
		}
		if m.Make == nil {
			continue
		}
		parts, err := m.Make(core)
		if err != nil {
			return Modules{}, fmt.Errorf("module %s: %w", m.Name, err)
		}
		added = append(added, parts)
		maps.Copy(counted.added, parts.Counts)
		if parts.Plans != nil {
			// A flag can be on for the teams of a plan.
			limited.keeper = parts.Plans
			flags.SetPlans(parts.Plans)
		}
	}
	reader.Show(targets, teamPlan)
	document, err := api.Document(descriptions...)
	if err != nil {
		return Modules{}, fmt.Errorf("description: %w", err)
	}
	return Modules{
		People:        people,
		RoleStore:     roles,
		Features:      flags,
		Installed:     installed.Names(),
		Added:         added,
		Activity:      activity,
		Groups:        groups,
		Categories:    categories,
		Document:      document,
		Metrics:       in.Metrics,
		Reporter:      in.Reporter,
		Tracer:        in.Tracer,
		RoleNews:      admin.RoleNews{TX: db, Announcements: roles, Notices: notifier},
		Reader:        reader,
		RoleAdmin:     roleAdmin,
		Configuration: &admin.Configuration{TX: db, Settings: settings, Roles: roleAdmin, Auditor: recorder, Languages: wordings},
		Translations:  wordings,
		Redis:         in.Redis,
		Changes:       changes,
		Audit:         recorder,
		Center:        center,
		Editor:        editor,
		Hub:           hub,
		Notifier:      notifier,
		Auth:          authService,
		Authorizer:    authorizer,
		Cookies:       security.Cookies{Secure: strings.HasPrefix(in.Config.AppOrigin, "https://")},
		Dispatcher: notifications.Dispatcher{
			Repository: deliveries, Queue: in.Queue, Box: box, Mail: in.Mail, SMS: in.SMS, Logger: in.Logger,
			Observe: in.Metrics.Message, Push: in.Push, Devices: devices,
		},
		Factors:   factors,
		Files:     fileService,
		Passwords: passwords,
		Sessions:  sessions,
		Settings:  settings,
		TeamRoles: teamRoles,
		Teams:     teamService,
		Users:     userService,
	}, nil
}
