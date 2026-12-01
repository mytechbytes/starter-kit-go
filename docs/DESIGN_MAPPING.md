# Design mapping

How the screens in `web-design-only` map to the starter kit. `web-design-only` is read-only reference: the working
frontend is a copy in `frontend/`.

Companion documents: [ARCHITECTURE.md](ARCHITECTURE.md), [DATABASE_DESIGN.md](DATABASE_DESIGN.md).

## 1. What the design is

A React admin application that already works against an in-browser demo server.

| Area | In the design |
|---|---|
| Stack | React 19, TypeScript, Vite 8, Tailwind 4, shadcn/ui on Base UI, Lucide, TanStack Query and Table v9, React Hook Form, Zod 4, Zustand, Recharts |
| Data access | Only through `src/api`; every answer is checked against `src/api/schema.ts`. Contract in `docs/API.md` |
| Auth | Sign in, register, forgot and reset password, accept invitation. Cookie or bearer token |
| Authorization | `useCan('users.update')`; one role per user; permission keys `<area>.<action>` |
| Theme | Colours only in `src/theme.css`; light and dark follow the computer |
| Security posture | Runs under a strict Content-Security-Policy; no inline styles from libraries, Zod in `jitless` mode |
| Tests | Vitest + Testing Library, one Playwright spec, source rules in `src/test/rules.test.ts` |
| Not connected | Teams, Team members, Billing, 2-step verification, Restricted members, "Unverified" email label |

The package list supplied with the requirements is the design's own `package.json`. The frontend uses it unchanged,
with the design's lock file, and needs no additional runtime package.

## 2. Screens

Action: **Reuse** (wire to the real API), **Adapt** (same layout, changed fields or behaviour), **Build** (drawn only,
or missing), **Remove**.

| Address | Design file (`src/…`) | Module | Action | Changes |
|---|---|---|---|---|
| `/sign-in` | `features/auth/sign-in-page` | 1.1 | Adapt | Tabs for email and mobile; Google, Microsoft, Apple buttons; remember me; resend verification; remove demo hint |
| `/register` | `features/auth/register-page` | 1.2 | Adapt | First and last name; terms and privacy acceptance; social and mobile options; configurable required fields; "check your email" result |
| `/forgot-password` | `features/auth/forgot-password-page` | 1.1 | Reuse | Remove `DemoMail` |
| `/reset-password` | `features/auth/reset-password-page` | 1.1 | Adapt | Password strength meter; remove client token handling |
| `/accept-invitation` | `features/auth/accept-invitation-page` | 8.1 | Adapt | Platform invitation (an administrator added the user); terms acceptance |
| `/` | `features/dashboard/dashboard-page` | 8.4 | Adapt | Same panels, platform data (section 4). People without platform access see their own overview |
| `/users` | `features/users/users-page` | 8.1 | Adapt | Statuses pending, invited, active, suspended, deactivated; more filters; suspend action |
| `/users/new` | `features/users/new-user-page` | 8.1 | Adapt | Default role comes from settings, not the literal `viewer` |
| `/users/:id` | `features/users/user-page` | 8.1 | Adapt | Tabs: details, teams, activity, sessions, registration; send password reset |
| `/roles` | `features/roles/roles-page` | 8.2 | Adapt | Platform and team scope filter |
| `/roles/new` | `features/roles/new-role-page` | 8.2 | Adapt | Choose scope |
| `/roles/:id` | `features/roles/role-page` | 8.2 | Adapt | Add "users with this role" list |
| `/roles/permissions` | `features/roles/permissions-page` | 8.3 | Adapt | Platform and team tabs, so a role only shows permissions of its scope |
| `/profile` | `features/account/profile-page` | 2 | Adapt | Avatar upload, completion status, new fields. Job and Compensation removed (done) |
| `/settings/profile` | `features/settings/profile-section` | 2 | Adapt (done) | Picture, names, designation, company, timezone, language, country, custom fields; email and mobile shown, changed under Security |
| `/settings/security` | `features/settings/security-section` | 3 | Adapt + Build | Email change with verification; password strength; TOTP; connected accounts; sessions; login history. Drop "Restricted members" |
| `/settings/teams` | `preview-sections` → `TeamsSection` | 4 | Build | Real teams, create, manage, switch |
| `/settings/members` | `preview-sections` → `TeamMembersSection` | 5 | Build | Members and invitations of the current team |
| `/settings/notifications` | `other-sections` → `NotificationsSection` | 6 | Adapt | Category by channel switches. Drop "Weekly summary" (not required) |
| `/settings/billing` | `preview-sections` → `BillingSection` | 7 | Build (done) | Current team’s plan and latest invoices; "Payment method" shows cash; "Billing email" is not required and is gone |
| `/settings/workspace` | `other-sections` → `WorkspaceSection` | 8 | Adapt | Platform settings: registration, required fields, verification, session timeout |
| `/settings/export` | `other-sections` → `ExportSection` | 2 | Reuse | Export built by the server |
| `/settings/delete` | `security-section` → `DeleteSection` | 2 | Adapt | Password, or a fresh OTP or provider sign-in for accounts without one; refused for a sole team owner |
| `/theme` | `features/theme/theme-page` | – | Reuse | |
| `/assets`, `/events`, `/collections`, `/orders`, `/analytics` | placeholders from `app.config.ts` | – | Remove | Media-platform menu entries, outside the requirements |

## 3. Missing screens

Each is composed from existing building blocks; none needs a new UI library. Built: 1–5 and 10 (phase 3); 6–9
(phase 4); 11–17 (phase 5); 18 and 23 (phase 6); 19 and 20 (phase 7); 21 and 22 (phase 8).

| # | Screen | Address | Built from |
|---|---|---|---|
| 1 | Mobile number and OTP (sign in, register) | `/sign-in`, `/register` | `AuthLayout`, `Form`, `SelectField` (country code), `TextField` with `autocomplete="one-time-code"` |
| 2 | Verify email | `/verify-email#token=` | `AuthLayout`, `Notice`, `Problem`, `useLinkToken`; asks for the password of a new account |
| 3 | Social sign-in result and errors | `/auth/callback` | `AuthLayout`, `Problem` |
| 4 | Finish registration (social or mobile) | `/complete-profile` | `AuthLayout`, `Form` |
| 5 | Link an existing account | `/link-account` | `AuthLayout`, `Notice`, `Form` |
| 6 | Two-factor challenge | `/two-factor` | `AuthLayout`, `Form` |
| 7 | Two-factor setup and recovery codes | dialog in Security | `Dialog`, `SettingRow` |
| 8 | Sessions and devices | Security section | `SettingRow`, `Status`, `confirm` |
| 9 | Login history and security activity | `/settings/security/history`, `/activity` | `ListPage` |
| 10 | Terms and privacy | `/terms`, `/privacy` | `AuthLayout`; **placeholder text the product owner must replace** |
| 11 | Team switcher | sidebar header | `DropdownMenu`, `SidebarMenuButton` |
| 12 | Teams list and create | `/settings/teams` | `SettingRow`, `FormDialog` |
| 13 | Team details, logo, settings, archive, transfer ownership | `/teams/:teamId` | `TabLinks`, `ColumnsForm`, `PictureField`, `confirm` |
| 14 | Team members and invitations; every invitation and what became of it | `/teams/:teamId/members`, `/invitations` | `ListPage`, `FormDialog`, `Status` |
| 15 | Member details | `/teams/:teamId/members/:memberId` | `Facts`, `Part`, `Lines` |
| 16 | Team roles | `/teams/:teamId/roles` | `SettingRow`, `PermissionMatrix` (taken out of `permissions-page`, used by both) |
| 17 | Team invitation (accept or reject) | `/team-invitation#token=` | `AuthLayout` |
| 18 | All notifications | `/notifications` | `ListPage`, `TabLinks` |
| 19 | Team billing, invoices, invoice, payments | `/teams/:teamId/billing[/invoices[/:invoiceId]]`, `/payments` | `StatCard`, `Part`, `SettingRow`, `ListPage`, `Facts`, `Table` |
| 20 | Admin: billing overview, invoices and their editor, record cash payment, payments, plans, subscriptions, settings | `/admin/billing/*` | `StatCard`, `ListPage`, `FormPage`, `FormDialog`, `SettingRow` |
| 21 | Admin: teams | `/admin/teams` | `ListPage` |
| 22 | Admin: audit log | `/admin/audit` | `ListPage` |
| 23 | Admin: notification templates | `/admin/templates`, `/:event/:channel` | `SettingRow`, `ColumnsForm`, `TextAreaField` |

## 4. Dashboard panels

Same components and layout; the sample media data is replaced.

| Design panel | Component | Platform data |
|---|---|---|
| Four stat cards | `StatCard` | Total users, active users, teams, pending invitations |
| Platform performance | `ComparisonChart` | Registrations, this period against the one before |
| Asset ingestion | `ColumnChart` | Sign-ins per day; one word on system health |
| Recent activity | `ActivityFeed` | Latest audit entries |
| Top collections | `Ranking` | Largest teams |
| Sales by licence type | `DonutChart` | Payments by status, one currency at a time (at most three parts) |
| Top publishers | `Ranking` | Recent registrations |

Payment totals are grouped by currency and never summed across currencies. A system health panel (database, cache,
storage, worker, messages) reuses `Panel` and `Status`. A fifth stat card shows total payments. Panels a person may not
see are left out. `StatCard` and `Ranking` show a figure without a change where there is none to compare.

## 5. Components and code carried over

| Kept as is | Kept with changes | Removed |
|---|---|---|
| `components/ui/*` | `api/*`: new endpoints, refresh handling, no stored token | `api/mock/*` (demo server; now the tests' stand-in) |
| `components/dashboard/*` | `auth/*`: permission scopes, current team | `api/demo.ts`, `components/app/demo-mail` |
| `components/app/{page,form,list*,actions,confirm,details,tabs,settings-layout,select-one,global-search}` | `components/app/app-shell` (team switcher), `notifications` (live updates), `user-menu` | `components/app/design-only` (once nothing uses it) |
| `theme.css`, `styles.css`, `lib/*`, `hooks/*` | `app.config.ts`, `routes.tsx` | `public/data.json`, `dist/`, `preview-sections.tsx` |

The demo server moved to `src/test/fake-api` as a test double, so the design's screen tests keep covering the screens
while the real addresses are built. The application cannot import it (a source rule checks this). It changes together
with the contract. No mocking library was added.

Done in phase 2: the demo mode, stored token and media menu entries are removed; sign-in uses cookies with shared
renewal; the session carries teams and scoped permissions; `email` may be null; the five account states are shown.
Done in phase 3: the sign-in, register, forgot and reset screens of section 2, with a `CheckboxField` added to the
form components. Done in phase 4: `/profile`, `/settings/profile`, `/settings/security`, `/settings/export` and `/settings/delete`, with
an `Avatar` component. "2-step verification" is connected and "Restricted members" and the design-only label under the
email are gone. Email and mobile number are both changed under Security.
Done in phase 5: `/settings/teams` and `/settings/members` show real teams and keep the design's rows; the switcher
sits in the sidebar header; each team has its own pages. Two pieces of the design became shared components,
`PermissionMatrix` and `PictureField`, and `ListPage` takes content above its heading. `preview-sections.tsx` now holds
only the design's Billing section (phase 7).
Done in phase 6: the bell shows real notifications and updates by itself; `/settings/notifications` keeps the design's
rows with a switch for each channel in place of its three fixed choices ("Weekly summary" is not required and is gone).
`form.tsx` gained `TextAreaField`. `ListPage` now calls a column's `cell` as a function in the table, as it already did
in the grid: mounting it as a component remade the cells whenever a list was redefined, losing clicks on them.
Done in phase 7: billing's screens, a "Billing" group in the menu and a Billing tab on each team. `StatCard` can show a
figure without a change and trend, `RowMenu` is shared with the table of an invoice's payments, and `WithTeam` accepts
any of several permissions. `preview-sections.tsx` and `components/app/design-only` are removed: nothing in the design
is left unconnected. `lib/money.ts` is new.
Done in phase 8: the users, roles, permission mapping, dashboard and workspace screens work against the real server.
Users gain a suspend action and a tabbed page (details, teams, activity, sessions, registration); roles are platform or
team, with the mapping tabbed by kind; the workspace settings gain joining, team, terms and profile-field rows; the
accept-invitation page asks for the terms. `/admin/teams`, its team page and `/admin/audit` are new. The media sample
figures and their formatters are gone, as is the literal `viewer` default role. The paths of the screens are the
design's; their API addresses are under `/admin`.
The rest of section 2 follows in each screen's phase.

Done in phase 9: moments are shown in the signed-in person's time zone, which the session now carries.

Added afterwards, composed from the same building blocks: a theme switcher and a language switcher in the top bar and on
the sign-in screens (the design only followed the computer's theme and had one language); screens for languages and
wording, sent messages and deleted accounts; "Help signing in" on a user's page; adding and removing members on an
administrator's team page; exporting the audit log. See [LANGUAGES_AND_THEMES.md](LANGUAGES_AND_THEMES.md).

## 6. Contract changes

The design's `docs/API.md` conventions are the base: paging as `page`, `pageSize`, `sort`, `q`; answers as
`{ items, total, page, pageSize }`; `410` for used or expired links; link tokens after `#` and sent in request bodies;
its thirteen server rules.

| Design | Starter kit | Why |
|---|---|---|
| Base address set by `VITE_API_URL` | `/api/v1`, same origin | Required; avoids CORS |
| Bearer token may be kept in `sessionStorage` | `HttpOnly` cookies only | Required: no tokens in script-readable storage |
| No refresh tokens | One shared refresh on `401`, then retry once | Required: rotation |
| `{ error: { message, fields } }` | adds `code` | Consistent error codes |
| `user.email` always a string | may be `null`; adds `phone` | Mobile-only accounts |
| `user.name` | keeps `name` as the display name; the profile adds `firstName`, `lastName` | Required profile fields |
| Session `{ user, permissions }` | adds `teams`, `activeTeamId`, `teamPermissions` | Multi-team |
| Status `active`, `invited`, `disabled` | `pending`, `invited`, `active`, `suspended`, `deactivated` | Required states |
| Permission `users.update` | `platform:users.user.update` | Module, resource, action and scope |
| `/permissions`, `/roles`, `/users` | under `/admin/…` | Required API groups |
| `POST /notifications/read` | adds list paging, read all, archive, delete, live stream | Module 6 |
| `/profile/jobs`, `/profile/compensation` | removed | Outside the requirements (D2) |

The Content-Security-Policy gains `img-src 'self' data: blob:` for the TOTP QR code and the preview of a picture before
upload.

## 7. Requirement coverage

| Module | Screens above | Backend module |
|---|---|---|
| 1 Authentication | `/sign-in` … `/accept-invitation`, missing 1–6, 10 | `auth` |
| 2 Profile | `/profile`, `/settings/profile`, export, delete | `users` |
| 3 Security | `/settings/security`, missing 7–9 | `security` |
| 4 Teams | `/settings/teams`, missing 11–13, 16 | `teams` |
| 5 Members | `/settings/members`, missing 14, 15, 17 | `teams` |
| 6 Notifications | bell, `/settings/notifications`, missing 18, 23 | `notifications` |
| 7 Billing | `/settings/billing`, missing 19, 20 | `billing` |
| 8 Administration | `/`, `/users*`, `/roles*`, missing 21, 22 | `admin`, `rbac`, `audit` |

## Colours changed for contrast

The accessibility audit ([ACCESSIBILITY.md](ACCESSIBILITY.md)) found colours of the design below WCAG 2.1 AA. Only the
application's `theme.css` was changed:

| Token | Design | Application |
|---|---|---|
| `--muted-foreground`, light | `#64748b` | `#5b6b82` |
| `--destructive`, light | `#dc2626` | `#b91c1c` |
| `--input`, light | `#cbd5e1` | `#7f8da3` |
| `--input`, dark | `#334155` | `#596c8f` |

A heading in the side menu is also a little less transparent (`components/ui/sidebar.tsx`).
