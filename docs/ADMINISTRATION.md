# Administration

What the platform's administrators do: people, roles, teams, the audit log, sent messages, settings and the dashboard.
Billing's administration is in [BILLING.md](BILLING.md), message wording in [NOTIFICATIONS.md](NOTIFICATIONS.md),
languages and screen wording in [LANGUAGES_AND_THEMES.md](LANGUAGES_AND_THEMES.md).

Everything here is under `/api/v1/admin`, guarded by a platform permission, and written to the audit log.

## The rule that runs through it

**Nobody acts on someone who can do more than they can, nor gives more than they have.**

- "Can do more" compares **platform** permissions. A person's `own` permissions give no power over anyone, so they do
  not count.
- It is asked again inside the transaction that makes the change. Changes to who holds access wait for one another, so
  two administrators turning on each other at once cannot both succeed.
- Nobody changes their own role, or suspends, deactivates or deletes themself here.
- **One holder of a fixed role always remains**, even against someone whose own role was given every permission.

## The first administrator

`server administrator <email> [name]`, run on the server, makes one: see
[DEPLOYMENT.md](DEPLOYMENT.md#the-administrator-command). It is also the way back in when nobody with full access can
sign in.

## People

| Action | Permission | Rules |
|---|---|---|
| See, search, filter | `users.user.read` | Deleted accounts are listed apart |
| Add | `users.user.create` | An invitation is emailed; the role must be one the caller could hold |
| Edit details and role | `users.user.update` | See "Changing an address" |
| Activate | `users.user.update` | Only a suspended or deactivated account |
| Suspend | `users.user.update` | Only an active one |
| Deactivate | `users.user.update` | An active or suspended one |
| Delete | `users.user.delete` | Soft delete |
| Send the invitation again, a password link, a confirmation | `users.user.update` | |
| Sign out everywhere | `users.user.update` | |
| Turn off two-step verification; move to a new address | `users.user.recover` | See "Someone locked out" |
| Restore or erase a deleted account | `users.user.delete` | See "Deleted accounts" |

Several accounts can be activated, suspended, deactivated, deleted or invited at once, at most 100: **all of them, or
none**, with the one that stopped it named.

**Suspending and deactivating** sign the person out and withdraw every link sent to them. Activating brings back
neither. The two differ in meaning only: suspension is a sanction, deactivation a closing. The person is told by
email.

**Deleting** keeps the record, so that invoices and the audit log still name it. Its sign-ins, password, connected
providers, two-step secret and links are removed, it leaves every team, teams that were its alone are deleted, and its
address and number become free. Refused for the owner of a team that others belong to (hand the team on first) and for
the only administrator.

### Adding someone

The account starts `invited`: nothing signs in to it. The link works once, for 7 days, and following it lets the person
choose their name and password and accept the terms. It works with registration closed. Sending it again, correcting
the address, suspending or deleting the account stops the earlier link.

### Changing an address

- **Invited account:** changed at once, and the invitation sent to the new address.
- **Active account:** a link goes to the new address, and **the account keeps its old one until the person, signed in,
  follows it**. An administrator therefore cannot move an account to an address of their own choosing and take it over.
  Someone who can no longer reach the old address needs "Someone locked out".

### Passwords

An administrator never sees or sets one. "Send password reset" emails the person the same link as "Forgot password".

### Someone locked out

On the account's page, Registration tab. Both need `users.user.recover` (Super Administrator and Administrator by
default), work only on another person whose rank the administrator reaches, and ask the administrator to **show again
who they are** (password, or a recent sign-in for an account without one). Both are audited.

**Be sure who you are talking to first.** Either action can hand an account to someone else; the application cannot
check an identity for you.

| Action | What happens |
|---|---|
| Turn off two-step verification | The second step and recovery codes are removed, every sign-in ends, the person is told |
| Move to a new address (active accounts) | A link, good once for 24 hours, goes to the new address; the old one is told. **Nothing changes until it is followed** and a new password chosen. Then the address changes, two-step verification is turned off, connected providers are disconnected, passkeys are removed and sign-ins end |

A recovery waiting is cancelled by any complete sign-in to the account, by a change of its address, and by suspending,
deactivating or deleting it. So an owner who still has access stops it by signing in.

### Deleted accounts

Users → Deleted accounts (`/users/deleted`).

- **Restore** brings back the account, its role and profile, **not its teams**. An account that was active is sent an
  invitation, since its password went with the deletion; suspended and deactivated ones stay so, without one. Refused
  if another account now has the address or number, and for a registration never confirmed.
- **Erase** removes what says whose it was: name, address, number, picture, sign-in history, messages. It asks the
  administrator to show who they are, and cannot be undone. The audit log and invoices keep the account's identifier.
- Deleted accounts are not erased by themselves; decide how long you keep them.

## Roles and permissions

Two kinds of role are managed here: **platform roles**, held by users, and **team roles every team shares**. A team's
own roles are the team's business ([TEAM_MANAGEMENT.md](TEAM_MANAGEMENT.md#roles)).

| Rule | |
|---|---|
| Built-in roles | Keep their names; cannot be deleted |
| Fixed roles (Super Administrator, Team Owner) | Permissions cannot change |
| One's own role | Its permissions cannot be changed by its holder |
| Platform role | Holds `platform` and `own` permissions; nothing goes in or comes out that the caller lacks |
| Team role | Holds `team` permissions, never ownership; brings what it is no use without; **reaches every team at once** |
| Role for new accounts | Cannot hold any platform permission, whether set in the settings or by editing the role |
| Deleting | Refused while anyone holds it, an open invitation names it, or a setting gives it |

By default only the Super Administrator creates, changes and deletes roles.

When what a platform role or a shared team role may do changes, **everyone who holds it is told** in the application,
except whoever changed it. The worker does this a page at a time, so it takes a moment; edits made before everyone is
told are announced once.

## Teams

`teams.team.read` lists every team and who is in it. `.update` archives, restores, **hands a team to another active
member** (for an owner who cannot), and **adds or removes members**. `.delete` deletes. Personal teams cannot be changed
this way. The owner is told; so is a member added or removed. Archiving or deleting ends the team's plan. A deleted
team can be brought back (`teams.team.restore`, [SUPPORT.md](SUPPORT.md#deleted-teams)).

- Adding takes the address of an active account and any role but the owner's. Nothing is asked of the team or the person.
- The owner cannot be removed (hand the team on first), and administrators cannot add or remove themselves.
- Administrators do not read a team's contents through team addresses.

## Audit log

`audit.log.read`. Every change records who, what, on what, from which address and device, and when, with details.
Search by action, person or team; filter by kind and period; follow one account from its page. Entries cannot be
changed or removed: the database refuses.

**Export** saves what the search and filters find as a CSV file, up to 50,000 entries; for more, narrow the dates. Cells
that a spreadsheet would read as formulas are written as text. Exporting is itself recorded.

## Sent messages

`notifications.delivery.read` (Super Administrator and Administrator). Every email and text message: to whom, which,
whether it was sent, how many tries, and what went wrong. What a message said is not shown: it is encrypted while
waiting and erased afterwards. Records are removed after 90 days.

## Settings

`settings.settings.read` and `.update` (by default only the Super Administrator changes them). Under Settings →
Workspace.

| Setting | Effect |
|---|---|
| Workspace name, support email | Shown to people and used in messages |
| Time zone, language | What a **new** account starts with |
| Allow registration | Whether people may create their own account |
| Confirm email addresses | Whether a new account must confirm before first signing in |
| Personal team | Whether a new person gets a team |
| Required registration fields | Optional fields insisted on |
| Role for new accounts, new members, former owners | Roles given without anyone choosing |
| Adding members directly | Only people already shared a team with, or anyone |
| Automatic sign-out | Idle minutes for sign-ins without "remember me" |
| Terms and privacy versions | Recorded with each acceptance; raising one does not ask existing people again |
| Profile fields | Up to 20 further fields in everyone's profile. Removing one keeps what was written and shows none of it |

## Feature flags

`features.flag.read` to look, `.update` to change (by default only the Super Administrator). Switch billing, creating
teams and signing in by provider or mobile number off and on, and add flags for new code to ask about, on for everyone
or [for some teams](FEATURE_FLAGS.md#flags-for-some-teams). What each one does while off, and what to check first:
[FEATURE_FLAGS.md](FEATURE_FLAGS.md).

## Support and communication

Maintenance mode, announcements, viewing the application as someone, deleted teams and browser notifications:
[SUPPORT.md](SUPPORT.md).

## Dashboard

`dashboard.dashboard.read`. Totals (users, active in the period, teams besides personal ones, invitations waiting), new
registrations against the period before, sign-ins per day, and system health. Four parts need their own permission and
are left out otherwise:

| Part | Needs |
|---|---|
| Total payments and payments by status, one currency at a time | `billing.payment.read`, with the `billing` feature on |
| Recent registrations | `users.user.read` |
| Recent activity | `audit.log.read` |
| Largest teams | `teams.team.read` |

Days are counted in UTC.

**System health** looks at the database, its version, the cache, file storage, the background worker (it must have been
heard from in the last minute) and messages (waiting over five minutes, or given up in the last day). It says only that
something is wrong; the logs say why. For monitoring from outside, use `/readyz`.

## Where it is

| What | Where |
|---|---|
| People, deleted accounts, teams, audit, messages, settings, dashboard, role notices | `backend-go/internal/modules/admin` |
| Roles | `backend-go/internal/modules/rbac/administration.go` |
| Invitations, links and removals | `backend-go/internal/modules/auth/platform_invitations.go`, `assisted.go` |
| Team changes | `backend-go/internal/modules/teams/administration.go` |
| Reading across modules | `backend-go/internal/modules/admin/postgres/lists.go` |
| Screens | `frontend/src/features/{admin,users,roles,dashboard,translations}`, `features/settings/workspace-section.tsx` |
| Tests | `backend-go/internal/app/{admin,assisted,administration_gaps}_test.go`, `frontend/src/test/{admin,administration,assisted,users,roles,dashboard}.test.tsx`, `frontend/e2e/{admin,assistance}.spec.ts` |

The admin module owns only the settings. To change anything else it asks the module that owns it.

## Extending

**An administration address.** Add it in `admin/http.go` behind `may(permission)`. A test walks every `/admin` address
as people without the permission, with permission only to read, and with the dashboard's alone; it covers a new one by
itself.

**A permission.** See [AUTHORIZATION_RBAC.md](AUTHORIZATION_RBAC.md#adding-a-permission).

**An action on accounts.** Add it to `admin/people.go` inside `do`, which has already checked who is acting on whom.

**A setting.** Add it to `Platform` in `admin/platform.go` with its stored name and its check, a row to a migration, and
a row to the workspace screen.

**A dashboard figure.** Add it to the reader, the overview (with the permission it needs), the contract and a panel.

**Something to check for health.** Add it to `internal/app/monitor.go`, or to the readiness checks in `cmd/server`.

## Not here

- Erasing a deleted team for good.
- Restoring a deleted account's teams.
- Sending a failed message again: its content is not kept.
- Changing anything while viewing as a user.
- Feature flags for particular people.
