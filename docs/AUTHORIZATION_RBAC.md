# Authorization

## Model

A **permission** is `scope:module.resource.action`, such as `team:members.member.invite`.

| Scope | Applies to | Held through |
|---|---|---|
| `platform` | the whole installation | the platform role |
| `own` | what belongs to the caller | the platform role |
| `team` | one team | the role in that team |

A user has one platform role and, in each team, one team role. The same person can own one team and only read another.

| Seeded role | Scope | Holds | Can be edited |
|---|---|---|---|
| Super Administrator | platform | all `platform` and `own` | no (locked) |
| Administrator | platform | `platform` except changing roles and settings; all `own` | yes |
| User | platform | all `own`; given to new accounts | yes |
| Team Owner | team | all `team` | no (locked) |
| Team Admin | team | read and edit the team, manage members, read roles and billing | yes |
| Member | team | read the team, members and roles | yes |

The full list is in `backend-go/migrations/000005_reference_data.up.sql`.

## Enforcement

Guard every route. Code names permissions, never roles.

```go
guard := rbac.Guard{Authorizer: modules.Authorizer, Responder: responder}

r.With(guard.Require("platform:users.user.read")).Get("/admin/users", list)

r.With(guard.RequireTeam("team:members.member.invite")).Post("/teams/{teamId}/invitations", invite)
```

The path parameter must be named `teamId`. In the handler take the team from `rbac.TeamFrom(ctx)`, and include its id in
every query on team data.

| Caller | Answer |
|---|---|
| Not signed in | 401 |
| `Require` without the permission | 403 |
| `RequireTeam`, not an active member, or no such team | 404, so teams cannot be discovered |
| `RequireTeam`, member without the permission | 403 |

Rules that hold everywhere:

- Only an active, undeleted account holds anything. A suspended membership or a deleted team gives nothing.
- A platform permission does **not** open team routes. Administrators use `/admin` routes.
- The active team in a session only chooses what screens show. It is never evidence of access.
- Permissions are read at each request, so a change applies at once.
- In an archived team only reading, restoring and deleting remain.

## Enforced by the database too

- A platform role cannot hold a team permission, nor the reverse.
- A member cannot be given a platform role, or another team's role.
- A role's scope and team cannot change.
- A person has one membership per team.

## Routes today

| Routes | Permission |
|---|---|
| `GET /profile`, `/profile/activity`, `/profile/export` | `own:profile.profile.read` |
| `PATCH /profile`, the picture | `own:profile.profile.update` |
| `GET /security…` | `own:security.security.read` |
| Changing password, email, number, providers, two-step, ending a session | `own:security.security.update` |
| `POST /profile/deactivate`, `/profile/delete` | `own:profile.account.delete` |
| `GET /teams` | signed in |
| `POST /teams` | `own:teams.team.create`, with the `team_creation` feature on |
| `GET /teams/{teamId}`, `POST …/switch`, `…/leave` | `team:teams.team.read` |
| `PATCH /teams/{teamId}`, the logo | `team:teams.team.update` |
| `DELETE /teams/{teamId}`, `POST …/archive`, `…/restore` | `team:teams.team.delete` |
| `POST /teams/{teamId}/ownership` | `team:teams.ownership.update`, and being the owner |
| `GET …/members…`, `…/invitations` | `team:members.member.read` |
| `POST …/members` | `team:members.member.create` |
| `PATCH …/members/{id}`, `…/suspend`, `…/reactivate` | `team:members.member.update` |
| `DELETE …/members/{id}` | `team:members.member.remove` |
| `POST`, `DELETE …/invitations…`, `…/resend` | `team:members.member.invite` |
| `…/roles` | `team:authorization.role.read`, `.create`, `.update`, `.delete` |
| `POST /team-invitations/check`, `/reject`, `/register` | public: the link's token |
| `POST /team-invitations/accept` | signed in as the invited address |
| `GET /team-invitations`, `POST …/{id}/accept`, `/reject` | signed in; only invitations to one's confirmed address |
| `GET /notifications…`, the live stream | `own:notifications.notification.read` |
| Changing notifications and choices | `own:notifications.notification.update` |
| `GET /admin/notification-templates` | `platform:notifications.template.read` |
| Changing or previewing wording | `platform:notifications.template.update` |
| `GET /admin/users…` | `platform:users.user.read` |
| `POST /admin/users` | `platform:users.user.create` |
| Changing an account, its actions, `/bulk` | `platform:users.user.update`; deleting `.delete` |
| `/admin/roles…` | `platform:authorization.role.read`, `.create`, `.update`, `.delete`; members also need `users.user.read` |
| `GET /admin/permissions` | `platform:authorization.permission.read` |
| `POST /admin/users/{id}/two-step-off`, `…/recovery` | `platform:users.user.recover` |
| `GET /admin/deleted-users`; restoring, erasing | `platform:users.user.read`; `.delete` |
| `/admin/teams…` | `platform:teams.team.read`, `.update` (also adding and removing members), `.delete` |
| `GET /admin/deleted-teams`; restoring | `platform:teams.team.read`; `.restore` |
| `POST /admin/users/{id}/view` | `platform:users.user.impersonate`; `POST /support/end` needs only the view's cookie |
| `GET /maintenance` | public |
| `/admin/maintenance` | `platform:maintenance.mode.update`; changes during it also `.bypass` |
| `GET /announcements`, putting one away | signed in; only those meant for the caller |
| `/admin/announcements…` | `platform:announcements.announcement.read`, `.update` |
| `GET /notifications/push` | `own:notifications.notification.read`; changing devices `.update` |
| `GET /admin/audit`, `…/export` | `platform:audit.log.read` |
| `GET /admin/deliveries` | `platform:notifications.delivery.read` |
| `GET /admin/i18n…` | `platform:translations.translation.read` |
| Changing languages and wording | `platform:translations.translation.update` |
| `GET /i18n/…`, `GET /features` | public |
| `GET /admin/features` | `platform:features.flag.read` |
| Adding, switching and deleting flags | `platform:features.flag.update` |
| `PUT /profile/language` | `own:profile.profile.update` |
| `/admin/settings` | `platform:settings.settings.read`, `.update` |
| `GET /admin/dashboard` | `platform:dashboard.dashboard.read`; some parts need more |
| `/teams/{teamId}/api-keys…` | `team:integrations.key.read`, `.update`; with the `integrations` feature on |
| `/teams/{teamId}/webhooks…` | `team:integrations.webhook.read`, `.update`; with the `integrations` feature on |
| `GET /billing/currencies`, `/billing/plans` | signed in; every billing address also needs the `billing` feature on |
| `GET /teams/{teamId}/billing` | `team:billing.subscription.read`; balances need `.invoice.read` too |
| `GET …/billing/invoices…`, the PDF | `team:billing.invoice.read`; payments on an invoice need `.payment.read` too |
| `GET …/billing/payments` | `team:billing.payment.read` |
| `POST …/billing/invoices/{id}/pay`, `…/checkouts/{id}/check` | `team:billing.payment.create` |
| `/security/passkeys…` | `own:security.security.read`, `.update` |
| `/auth/passkey…`, `/auth/mfa/passkey…` | public; the passkey's answer, and for the second step the sign-in waiting for it |
| `GET …/billing/credit-notes/{id}/pdf` | `team:billing.invoice.read` |
| `GET …/billing/details`, `…/autopay` | `team:billing.subscription.read`; the page to save a card is shown only with `.details.update` |
| `PUT …/billing/details`; `POST`, `DELETE …/autopay`, `…/autopay/check` | `team:billing.details.update` (Team Owner, Team Admin) |
| `GET /billing/states` | signed in |
| `GET /teams/{teamId}/features` | `team:teams.team.read` |
| `GET /admin/feature-targets` | `platform:features.flag.read` |
| `POST /billing/{provider}/callback` | public; the provider's signature |
| `/admin/billing/unapplied`, giving money back | `platform:billing.payment.read`, `.update` |
| `/admin/billing/plans`, `/coupons` | `platform:billing.plan.read`, `.create`, `.update` |
| `/admin/billing/credit-notes/{id}/pdf` | `platform:billing.invoice.read` |
| `/admin/billing/subscriptions…`, `/teams` | `platform:billing.subscription.read`, `.update` |
| `/admin/billing/invoices…`, `/summary` | `platform:billing.invoice.read`, `.create`, `.update` |
| `/admin/billing/payments…`, recording on an invoice | `platform:billing.payment.read`, `.create`, `.update` |
| `/admin/billing/settings` | `platform:settings.settings.read`, `.update` |

The sign-in addresses are public except `/auth/me` and `/auth/logout-all`. A person's uploaded file is served to them,
to people in a team with them and to holders of `platform:users.user.read`; a team's to its members and to holders of
`platform:teams.team.read`; others get 404.

Two rules apply to every signed-in route besides its permission: while someone **views the application as another
person** nothing changes ([SUPPORT.md](SUPPORT.md#viewing-the-application-as-someone)), and during **maintenance mode**
only holders of `platform:maintenance.mode.bypass` change anything.

### Search and checklists

| Address | Needs |
|---|---|
| `GET /search` | A sign-in. People need `platform:users.user.read`, or `team:members.member.read` in their team; teams `platform:teams.team.read`, or `team:teams.team.read`; invoices `platform:billing.invoice.read`, or `team:billing.invoice.read` (issued ones only), and billing switched on |
| `GET`, `POST /onboarding…` | `own:profile.profile.read`, `.update` |
| `GET`, `POST /teams/{teamId}/onboarding…` | `team:teams.team.read`; a step is listed only to those who may take it |

Neither opens to an API key.

## Requests made with an API key

A key ([INTEGRATIONS.md](INTEGRATIONS.md)) acts as the person who made it, narrowed: it holds **no platform permission**,
in its own team only what both the key and that person hold now, and nothing in another. It reaches only the addresses
listed in `apikeys.Reachable`; every other one answers `403`. A new route is closed to keys until it is listed.

## In the web application

`GET /api/v1/auth/me` returns `permissions` (platform and own) and `teamPermissions` (active team). `useCan()` checks
the right list; `src/auth/permissions.ts` names the ones screens use. A team's own pages ask
`GET /teams/{teamId}`, which lists what the caller may do in that team (`teamMay`). All this only decides what is shown.

## Adding a permission

1. In a new migration, insert it into `permissions`, and grant it in `role_permissions` to the locked role of its scope
   (and others that should have it). A test fails if Super Administrator, Team Owner or User lacks one.
2. Guard the route with it.
3. If a screen needs it, add it to `src/auth/permissions.ts`.

## The first administrator

A new installation has no administrator, and production makes no sample accounts. `server administrator <email> [name]`,
run on the server, gives that person the built-in role that holds everything
([DEPLOYMENT.md](DEPLOYMENT.md#the-administrator-command)). It is the one place a role is chosen by its key; what a
person may do is still decided by permissions alone. It refuses an account whose address was never shown to be its
owner's.

## Who may change access

For team members and team roles the rules are in [TEAM_MANAGEMENT.md](TEAM_MANAGEMENT.md#roles): nobody grants more
than they hold, changes someone with more access, or changes themself, and a team's owner is replaced only by handing
the team on.

For platform roles, and for what administrators do to accounts, the rules are the same and compare **platform**
permissions: `own` permissions give no power over anyone else. They are asked again inside the transaction that makes
the change, changes to access wait for one another, and one active holder of a locked role always remains. Details:
[ADMINISTRATION.md](ADMINISTRATION.md).
