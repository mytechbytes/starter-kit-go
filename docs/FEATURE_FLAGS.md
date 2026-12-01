# Feature flags

Switching parts of the application on and off while it runs. A flag is on or off **for everyone**; one that was added
can instead be on [for some teams](#flags-for-some-teams) only.

## For administrators

Administration → Feature flags (`/admin/features`).

| Permission | Held by default by | Allows |
|---|---|---|
| `platform:features.flag.read` | Super Administrator, Administrator | Looking |
| `platform:features.flag.update` | Super Administrator | Switching, adding, renaming, deleting, choosing who gets one |

Every change is recorded in the audit log. It takes effect at once on every server instance, and within 15 seconds if
Redis could not carry the news. The screen of whoever switched follows at once; other open screens hide or show things on reload, or
when they next ask (after a minute, on returning to the window). The server refuses what is off either way.

### Built into the application

All start on.

| Key | While off |
|---|---|
| `billing` | Every billing address, for teams and administrators, is refused; billing menus, tabs, settings and dashboard figures are hidden; the worker bills nothing and sends no overdue notices; plan limits do not apply. Money already being paid online is still recorded |
| `team_creation` | Nobody makes a new team, administrators included. Personal teams are still made for new people |
| `social_sign_in` | Google, Microsoft and Apple are not offered: no sign-in, joining or connecting. Connected accounts are kept |
| `mobile_sign_in` | No sign-in or joining with a mobile number. Numbers on accounts are kept, can still be changed and still receive text messages |

| `passkey_sign_in` | Passkeys are not offered: no sign-in, second step or adding. Those kept can be removed |
| `integrations` | API keys are refused, webhooks send nothing, and their pages are hidden. Keys and webhooks are kept |

Things to know before switching:

- **Sign-in:** someone with no other way in cannot sign in while it is off. Someone with a confirmed email address can
  set a password with "Forgot password". Email and password sign-in cannot be switched off. While a way is off it does
  not count as one, so nobody can remove their other way and be left with only that.
- **Billing:** nothing is lost. When it is switched on again, the worker bills the periods that began meanwhile, and
  invoices that became overdue are chased. If you do not want that, end or change the subscriptions first. A team can
  still be archived or deleted, which ends its plan.
- **Integrations:** programs using a key stop working at once. What happens while it is off is never sent.
- People already signed in stay signed in.

### Added flags

For new code, or another application such as a mobile one, to ask about. **Add flag** takes a key (2 to 60 small
letters, digits, `.`, `_` or `-`, starting with a letter; it cannot be changed), a name and a description. A new flag is
off. Up to 200. Adding one changes nothing until code asks about it. Asking about a deleted flag answers "off".

**Anyone can read which keys exist and whether they are on**, without signing in. Do not put anything secret in a key.
Names and descriptions are shown to administrators only.

### Flags for some teams

**Choose who gets** an added flag: everyone, or only teams that match **any** of these. A flag that is off is off for all.

| Aim | Matches |
|---|---|
| Plans (up to 100) | Teams on one of them now, in a trial too. None while `billing` is off |
| Teams (up to 100) | Those named |
| Share of teams (0 to 100%) | That share, picked by a hash of the flag's key and the team: a team that has it keeps it as the share grows, and each flag picks differently |

Nothing chosen means no team has it. Built-in flags are for everyone or nobody, and there is no aiming at one person.

**A flag aimed at teams counts as off** wherever no team is asked about: `GET /features`, `useFeature`,
`flags.Enabled` and `whileOn`. Code for such a flag must ask about the team.

## For developers

Server, to refuse a request:

```go
r.With(whileOn("checkout.new_flow")).Post("/checkout", handle(h.checkout)) // in internal/app/router.go
```

Server, to ask inside a rule:

```go
on, err := flags.Enabled(ctx, "checkout.new_flow") // *features.Service, given to the module as an interface
```

A refusal is `403` with the code `feature_disabled` (`features.Off()`).

For a flag that can be aimed at teams, ask about the team the request is for:

```go
on, err := flags.EnabledFor(ctx, "reports.new", teamID) // everyone's flags answer the same for every team
```

```tsx
const newReports = useTeamFeature(teamId, 'reports.new') // from '@/auth/features'
```

`GET /api/v1/teams/{teamId}/features` answers the same shape as `/features`, for members of the team.

Screens:

```tsx
const newCheckout = useFeature('checkout.new_flow') // from '@/auth/features'
```

A whole page: give its entry in `routes.tsx` and `app.config.ts` a `feature`. The screens only stop offering; **guard the
server too**.

Other applications: `GET /api/v1/features` answers `{ "features": { "billing": true, "checkout.new_flow": false } }`.

**Making a flag part of the program** (so it exists everywhere without anyone adding it): add it to `BuiltIn` in
`backend-go/internal/modules/features/features.go` with its name and description, their Hindi in `server.hi.json`, and the
checks in the code it covers. Built-in flags start on and need no migration. If an administrator had already added a
flag with the same key, it keeps its on or off state and takes the program's name.

## Where it is

| What | Where |
|---|---|
| Rules, storage, addresses | `backend-go/internal/modules/features` |
| Sign-in checks | `backend-go/internal/modules/auth/switches.go` |
| Aiming at teams | `modules/features/targets.go`; `GET /admin/feature-targets` lists the plans and teams that can be named |
| Table | `feature_flags` (migration 16, aims in 25): a row only for a built-in flag someone has switched, and for added ones |
| Screens | `frontend/src/features/flags`, `frontend/src/auth/features.ts` |
| Tests | `backend-go/internal/app/features_test.go`, `frontend/src/test/features.test.tsx`, `frontend/e2e/features.spec.ts` |

## Not here

- Switching for some teams, people or plans only, or for a percentage of them.
- Scheduling a switch.
- Values other than on and off.
