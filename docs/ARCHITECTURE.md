# Architecture

Status: all nine phases are done.

Companion documents: [DESIGN_MAPPING.md](DESIGN_MAPPING.md), [DATABASE_DESIGN.md](DATABASE_DESIGN.md),
[SECURITY.md](SECURITY.md), [DEPLOYMENT.md](DEPLOYMENT.md), [LANGUAGES_AND_THEMES.md](LANGUAGES_AND_THEMES.md).

## 1. Decisions

Confirmed before the first migration.

| # | Question | Decision |
|---|---|---|
| D1 | Tenancy | **Teams only**; no organizations. A team is an independent workspace and the billing customer; users belong to many. Organization-based tenancy is planned as a separate starter kit |
| D2 | The design's Job and Compensation parts of the profile | **Removed.** HR data outside the requirements. The Overview tab shows teams and activity. Address and date of birth stay |
| D3 | A default team at registration | **Yes**, a personal team; a platform setting turns it off |
| D4 | Email verification before first sign-in | **Required**; a platform setting turns it off |

## 2. Shape

```mermaid
flowchart LR
  B[Browser: React app] -->|same origin /api/v1, cookies| P[Web server: static files and proxy]
  B -.->|Server-Sent Events| P
  P --> A[Go API]
  A --> DB[(PostgreSQL)]
  A --> R[(Redis)]
  R --> W[Go worker]
  W --> DB
  W --> M[Email provider]
  W --> S[SMS provider]
  A --> O[Google, Microsoft, Apple]
```

One Go binary with subcommands: `serve`, `worker`, `migrate`, `seed`, `healthcheck`. A modular monolith; no network
calls between modules.

## 3. Technology

| Concern | Choice | Note |
|---|---|---|
| Language | Go 1.27 | At least 1.27.4, which fixes known weaknesses; named in `go.mod` and the Dockerfile |
| HTTP | chi v5 | |
| Database | PostgreSQL 18, `pgx` v5, `sqlc` | `sqlc` runs from its container image |
| Migrations | golang-migrate, embedded in the binary | |
| Cache, limits, events | Redis 8, `go-redis` v9 | |
| Jobs | Asynq | Pre-1.0 (v0.26): kept behind a small queue interface |
| Passwords | Argon2id (`x/crypto`) | |
| Tokens | `golang-jwt` v5; random opaque refresh tokens | |
| OIDC | `go-oidc` v3, `x/oauth2` | |
| TOTP | `pquerna/otp` | |
| Pictures | Go's decoders and `x/image` | Re-encoded as 256 px JPEG, which drops metadata such as location |
| Phone numbers | `nyaruka/phonenumbers` | Port of libphonenumber |
| Validation | Written in each module | The few forms need messages worded for people; no library was added |
| PDF | `go-pdf/fpdf` with the Go fonts and Noto Sans Devanagari; `go-text/typesetting` | Draws one document; chosen over the `maroto` first planned. The shaper places Hindi, which the library cannot. Latin, Greek, Cyrillic and Devanagari |
| Logs | `log/slog`, JSON | |
| Config | Environment variables, read by the standard library, checked at start | |
| API description | Hand-written OpenAPI 3.1 | A test fails if routes and document differ |
| Live updates | Server-Sent Events | One direction is enough; uses the same cookies. Redis pub/sub between instances |
| Frontend | The design's packages, unchanged | See DESIGN_MAPPING.md |
| Tests | `go test` with Testcontainers; Vitest; Playwright | |
| Metrics | Prometheus `client_golang` | Behind one package |
| Traces | OpenTelemetry SDK, sent over HTTP | Behind one package; spans made by the application's own code |
| Error tracking | The Sentry envelope protocol, written here | Small, and what leaves is under the application's control |

## 4. Backend layout

```
backend-go/
  cmd/server/            subcommands
  internal/app/          connects modules, routes and sample data
  internal/platform/     config, database, cache, logger, httpx, middleware, health, security, secrets, ratelimit,
                         queue, mail, sms, storage, imaging, report, metrics, tracing, push, broadcast
  internal/shared/       who is calling, and where a request came from
  internal/modules/
    auth/                registration, sign-in methods, recovery, changes to one's credentials
    users/               accounts and profiles
    security/            sessions, devices, TOTP, login history
    teams/               teams, members, invitations
    rbac/                roles, permissions, the authorizer
    notifications/       events, templates, preferences, delivery, stream
    onboarding/          first-run checklists
    search/              one search over people, teams and invoices
    billing/             plans, coupons, subscriptions, invoices, credit, tax, payments, automatic charging, PDF
    audit/               append-only log
    files/               uploaded files and who may see them
    translations/        languages, shipped and changed wording, the server's messages in each
    features/            feature flags: what is switched on
    admin/               settings; administering people, roles, teams; audit log; dashboard
  migrations/  api/  Dockerfile
  Makefile  docker-compose.yml  compose.production.yml  .env.example
  deploy/                production proxy and database setup, monitoring rules, the two-instance test stack
  scripts/               settings, backup, restore, the commit check
```

The suggested `profiles`, `memberships`, `invitations`, `roles` and `permissions` packages are merged into `users`,
`teams` and `rbac`: each pair shares transactions and rules, and splitting them would only add interfaces between
parts that always change together.

Inside a module: `domain.go`, `service.go`, `repository.go` (interface), `postgres/` (sqlc queries and code),
`handler.go`, `dto.go`, tests.

Rules:

- A module writes only its own tables.
- A module uses another through an interface it declares itself; `internal/app` connects them. A module may use
  another's domain types, and any module may record audit entries.
- A transaction that spans modules is started by the calling service and carried in the context.
- External services (mail, SMS, identity providers, payments, file storage, queue) are interfaces in `platform` or the
  owning module.

## 5. Frontend layout

The design's structure is kept (`api`, `auth`, `components/{ui,app,dashboard}`, `features`, `lib`, `hooks`), because
its source rules and conventions depend on it. `app/` holds the application, its providers and routes. TanStack Query
holds server data; Zustand holds interface state only, beside the code that uses it.

## 6. Sign-in and sessions

| Item | Design |
|---|---|
| Access token | Signed JWT, 10 minutes, holds user and session id only |
| Refresh token | 256 random bits, stored as a hash, replaced at every use |
| Cookies | `HttpOnly`, `Secure`, `SameSite=Lax`; refresh cookie limited to the auth path |
| Reuse of an old refresh token | Ends the whole session and records a security event. A few seconds' grace covers two tabs refreshing together |
| Revocation | Ended sessions are marked in Redis for the access token's lifetime. If Redis cannot be asked, the database is; never assume valid |
| Remember me | 30 days with a persistent cookie; otherwise a browser-session cookie and the idle timeout from platform settings |
| CSRF | `SameSite`, a required `X-Requested-With` header on changes, and an `Origin` check |
| Passwords | Argon2id; 8–128 characters |
| Abuse | Redis limits by address and by account; temporary lock after repeated failures; the same answer whether or not an account exists, including at registration |
| OTP | Random 6 digits, kept hashed in Redis for 5 minutes, 5 attempts, 60 second resend wait, hourly and daily limits per number and address, optional country allow-list |
| TOTP | Secret encrypted at rest; hashed recovery codes; asked after every sign-in method |

### Social sign-in

Authorization code with PKCE, `state` and `nonce`, held in Redis and tied to the browser by a short-lived cookie.

- **No automatic linking by email.** If a provider's email matches an account, the person proves they own that account
  by signing in to it before the identity is attached. An emailed "connect" link was rejected: someone else can start
  that flow and the owner might approve it. Provider email claims are not equally
  trustworthy; Microsoft's in particular can be set by a tenant administrator.
- Identities are keyed by issuer and subject, never by email.
- Microsoft: with the multi-tenant endpoint the issuer differs per tenant and is checked explicitly.
- Apple: the answer arrives as a cross-site `POST`, so its state cookie is `SameSite=None; Secure` and the callback is
  exempt from the header check (`state` protects it). The client secret is a signed token made by the server. The name
  is sent only the first time. Apple does not accept `localhost`: trying it needs an HTTPS domain.
- A provider with no credentials configured is not offered.
- The last remaining way to sign in cannot be removed.

Details of every flow are in [AUTHENTICATION.md](AUTHENTICATION.md). Sessions and sign-in history belong to the
`security` module; `auth` owns credentials, identities and links.

## 7. Authorization

- A permission is `scope:module.resource.action`; scopes are `platform`, `team`, `own`.
- Platform roles hold `platform` and `own` permissions; team roles hold `team` permissions. The database enforces it.
- Handlers declare the permission they need; no code compares role names.
- Team routes take the team from the path and require an **active membership of that team**. Someone outside gets `404`.
  A platform permission does not open team routes; administrators use `/admin` routes, which are audited.
- The "current team" is a convenience for the interface and is never evidence of access.
- Nobody grants more than they hold, changes someone with more access, or changes their own role. The last active
  holder of a locked role, and a team's owner, cannot be removed without a successor.
- Every query on team data includes the team id; isolation tests cover each team route.
- Changes to a team lock its row, so that they happen one after another, and ask again what the caller holds.
  Details are in [TEAM_MANAGEMENT.md](TEAM_MANAGEMENT.md).

Seeded roles: Super Administrator (platform, locked), Administrator (platform), **User** (platform, `own` only, given
at registration, added because a new account needs a platform role), Team Owner, Team Admin, Member (team).

## 8. Notifications

A service raises an event. Within the same transaction the notification and one delivery row per channel are stored.
The worker sends them with retries, and a periodic sweep picks up any that were never queued. Delivery content is
encrypted and erased once sent. Wording is built in; what administrators change is stored per event, channel and
language. Security messages cannot be switched off in the application or by email. Open screens learn of changes over
Server-Sent Events, carried between servers by Redis. Details: [NOTIFICATIONS.md](NOTIFICATIONS.md).

Development uses Mailpit for email. The development SMS adapter also delivers into Mailpit, so no code is ever fixed or
shown by the API. It is refused when the environment is production. Production adapters: SMTP, and for SMS a Twilio
adapter and a generic webhook.

## 9. Billing

- The customer is a team. Plans, subscriptions, invoices and payments are separate.
- Money is an integer in the currency's smallest unit with an ISO 4217 code.
- Platform administrators record cash payments; team members with permission can read, download and pay online.
- A payment has a status of its own; the invoice's status, including partially paid, follows from its payments. A
  refund is a new record pointing at the payment. Records are never edited into something else, and the database
  refuses to delete or rewrite them.
- Recording takes an idempotency key and locks the invoice, so a double click cannot pay twice.
- The worker bills periods as they begin; one invoice per period is a database rule.
- `billing.Provider` takes money recorded by hand (cash); `gateway.Gateway` takes it online, with Razorpay the only
  implementation. No provider is called while a transaction holds an invoice
  ([BILLING.md](BILLING.md#online-payments)).

## 10. API

`/api/v1`. Success returns the resource or `{ items, total, page, pageSize }`. Refusal returns
`{ "error": { "code", "message", "fields?" } }`. Groups: `auth`, `users`, `profile`, `security`, `teams` (with
`members`, `invitations`, `roles`, `billing`), `notifications`, `billing`, `admin`, `i18n`, `features`. `/healthz` reports the process;
`/readyz` checks database and Redis.

## 11. Delivery plan

The requested phases, with two parts moved earlier because later work depends on them.

| Phase | Delivers | Done when |
|---|---|---|
| 2 Foundation ✔ | Both projects, Compose, migrations, errors, logging, health, OpenAPI skeleton; **permission model and middleware, audit writer** | A clean start migrates and seeds; checks pass |
| 3 Authentication ✔ | All sign-in and registration methods, recovery, sessions; **mail, SMS and worker** | Flows pass end to end; providers tested against a local stand-in |
| 4 Profile and security ✔ | Profile, picture, contact changes, TOTP, sessions, history, export, leaving | |
| 5 Teams ✔ | Teams, members, invitations, team roles | Isolation tests pass |
| 6 Notifications ✔ | Centre, preferences, templates, live stream | |
| 7 Billing ✔ | Plans, subscriptions, invoices, cash payments, refunds, PDF | Money and concurrency tests pass |
| 8 Administration ✔ | Users, roles, mapping, teams, dashboard, audit, settings | Access rules tested on every address |
| 9 Finalization ✔ | Security review ([SECURITY.md](SECURITY.md)), remaining documents, production Compose | Definition of Done checked item by item ([below](#13-definition-of-done)) |

Each phase carries its own tests and documentation. Phases 10 (monitoring), 11 (production infrastructure) and 12 (support and communication), and what comes next, are
in [ROADMAP.md](ROADMAP.md).

## 12. Limits known now

- Google, Microsoft, Apple, Twilio and a mail server with encryption have not been tried live; they need the owner's
  credentials. Automated tests use local stand-ins; each needs one manual check once configured.
- Terms and privacy texts are placeholders.
- Tax rules exist for India's GST only, without e-invoicing or reverse charge; have an accountant check them
  ([BILLING.md](BILLING.md#tax)). Automatic payment has never reached Razorpay.
- Invoice PDFs print `?` for scripts other than Latin, Greek, Cyrillic and Devanagari, and their Hindi cannot be
  searched or copied.
- Uploaded files are on a local volume or in S3-compatible object storage. No real storage service has been tried: the
  tests use a stand-in. Several instances have been tested on one machine only.
- Times in messages are UTC and say so. The lines a subscription writes on an invoice are in English. The Hindi wording has not been reviewed by a native speaker
  ([LANGUAGES_AND_THEMES.md](LANGUAGES_AND_THEMES.md#what-is-in-which-language)).
- There is no mobile application; the server serves wording for one.
- A theme choice belongs to a browser, not to the account.
- Viewing the application as someone is read-only. Browser notifications have not been tried against a real push
  service, and there is no mobile push ([SUPPORT.md](SUPPORT.md#not-tried-and-not-here)).
- Feature flags can be aimed at teams and plans, not at particular people ([FEATURE_FLAGS.md](FEATURE_FLAGS.md)).
  `plans.features` holds words only: what a plan allows is its limits and the flags aimed at it.
- The development Compose file runs everything as the database's owner; the production one uses a limited account.

## 13. Definition of Done

Checked on 28 November 2026, before languages, themes and the later additions, which
are covered by their own server, screen and browser tests. "Stand-in" means proven against a local substitute for the outside service, never the real
one.

| The kit is complete when | State | Shown by |
|---|---|---|
| A user can register and sign in | Done | `auth_test.go`; browser tests |
| Email and password authentication works | Done | `auth_test.go`, `account_test.go`; browser tests |
| Social login is configurable and functional | **Stand-in only**: Google, Microsoft and Apple never tried live | `social_test.go` |
| Mobile code authentication works with a configured SMS provider | **Stand-in only**: Twilio and webhook never tried live | `phone_test.go`, `platform/sms` tests; browser test through the development mailbox |
| A user can view and update their profile | Done | `profile_test.go`; browser tests |
| A user can manage security settings and sessions | Done | `account_test.go`, `second_step_test.go`; browser tests |
| Users can create and manage multiple teams | Done | `teams_test.go`; browser tests |
| Team owners can invite and manage members | Done | `teams_test.go`; browser tests |
| Team roles and permissions are enforced | Done | `teams_test.go`, `authorization_test.go` |
| Notifications can be created, delivered and managed | Done; email tried against a Mailtrap sandbox | `notifications_test.go`, `delivery_test.go`; browser tests |
| Cash payments can be recorded | Done | `module_billing_test.go`; browser tests |
| Invoices can be generated | Done | `module_billing_test.go`; browser tests |
| Administrators can manage users, roles and permissions | Done | `admin_test.go`; browser tests |
| Frontend screens follow the supplied design | Done, by comparison with the design; not signed off by its author | [DESIGN_MAPPING.md](DESIGN_MAPPING.md) |
| Backend APIs are documented | Done | `openapi.yaml`; `TestOpenAPIMatchesRoutes`, `TestEveryOperationIsDescribed` |
| Migrations work from a clean database | Done | `migrations_test.go` applies, undoes and reapplies all |
| Docker Compose starts the application | Done, development and production, on one machine; no public domain or real certificate tried | `make e2e`; [DEPLOYMENT.md](DEPLOYMENT.md) |
| Critical workflows have automated tests | Done | Server, screen and browser tests |
