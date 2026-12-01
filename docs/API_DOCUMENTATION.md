# API

The full description, with every parameter, body and answer of all 255 operations, is
[backend-go/api/openapi.yaml](../backend-go/api/openapi.yaml) (OpenAPI 3.1), served at `/api/v1/openapi.yaml`. To browse it, in `backend-go/`:

```bash
docker compose --profile docs up -d docs
```

then open http://localhost:8091.

Tests keep it true: it and the routes must name the same addresses; every operation must have a summary, a unique
name and a success answer; those that need a sign-in must say so and describe `401`; changes must describe `403`. The
screens check every answer they receive against the same shapes.

## Conventions

- Programs call the addresses marked `apiKey` with a team's key: [INTEGRATIONS.md](INTEGRATIONS.md).
- Base path `/api/v1`, on the application's own origin. JSON in and out; times are ISO 8601 in UTC.
- Success: `200` or `201` with a body, or `204`. `/notifications/stream` stays open and sends Server-Sent Events.
- Refusal: `{ "error": { "code", "message", "fields?" } }`. `fields` names inputs with what is wrong with each.
  `message` is written for people; decide on `code`.
- Unknown fields in a request body are refused.
- Bodies are limited to 1 MB; a picture upload, the one `multipart/form-data` request, to 5 MB.
- Lists take `page` (from 1), `pageSize` (at most 100) and `sort` (`-at` for newest first), and answer
  `{ "items", "total", "page", "pageSize" }`.
- `Accept-Language` chooses the language of `message` and `fields`, among those offered; English otherwise.
- Every answer has `X-Request-ID`, which also appears in the logs.

| Status | Codes |
|---|---|
| 400, 413, 415 | `bad_request` |
| 401 | `unauthorized`, `invalid_credentials` |
| 403 | `forbidden`, `cross_origin_refused`, `email_unverified`, `account_disabled`, `registration_closed`, `reauthentication_required`, `feature_disabled`, `captcha_required` |
| 404, 405 | `not_found`, `method_not_allowed` |
| 409 | `conflict` |
| 410 | `link_expired` |
| 422 | `validation_failed`, `invalid_code` |
| 429 | `rate_limited`, with `Retry-After` |
| 500 | `internal_error` |
| 502 | `provider_unavailable` (the payment provider, or the CAPTCHA) |

## Calling it

The API is made for the application's own screens: it signs in with cookies and has no API keys or tokens for other
programs. A client keeps cookies, and sends two headers with anything that changes something.

```bash
# Sign in. The cookies land in the jar.
curl -c jar -b jar http://localhost:5180/api/v1/auth/login \
  -H 'Content-Type: application/json' -H 'X-Requested-With: curl' \
  -d '{"email":"owner@example.com","password":"'"$SEED_PASSWORD"'"}'

# Read.
curl -b jar 'http://localhost:5180/api/v1/teams?page=1&pageSize=10'

# Change: X-Requested-With is required. A browser must also send the application's Origin.
curl -c jar -b jar -X POST http://localhost:5180/api/v1/auth/logout -H 'X-Requested-With: curl'
```

- The access token lasts 10 minutes. On `401`, call `POST /auth/refresh` once, then try again. Each refresh token works
  once; using a replaced one later ends the session.
- Signing in may answer `mfa_required` instead of `signed_in`: continue at `POST /auth/mfa/verify`.
- Sensitive changes take `currentPassword`.
- Team addresses are `/teams/{teamId}/…` and answer `404` to anyone not in the team.

## Addresses

| Area | Addresses |
|---|---|
| Health | `GET /healthz`, `GET /readyz` (outside the base path) |
| Sign-in | `GET /auth/config`, `/auth/me`; `POST /auth/login`, `/auth/refresh`, `/auth/logout`, `/auth/logout-all` |
| Joining | `POST /auth/register`, `/auth/email/check`, `/auth/email/verify`, `/auth/verification/resend`; `GET`, `POST /auth/registration` |
| Recovery | `POST /auth/password/forgot`, `/check`, `/reset` |
| Mobile | `POST /auth/otp/request`, `/auth/otp/verify` |
| Providers | `GET /auth/oauth/{provider}/start`, `GET`, `POST …/callback`, `POST …/link`; `GET /auth/link` |
| Second step | `GET /auth/mfa`, `POST /auth/mfa/verify` |
| Profile | `GET`, `PATCH /profile`; `POST`, `DELETE /profile/avatar`; `GET /profile/activity`, `/profile/export` |
| Own account | `POST /profile/password`, `/email`, `/email/resend`, `/phone/code`, `/phone/verify`, `/deactivate`, `/delete`; `DELETE /profile/email/pending`, `/profile/phone` |
| Security | `GET /security`, `/security/sessions`, `/security/logins`, `/security/activity`; `DELETE /security/sessions/{id}`, `/security/identities/{provider}`; `POST /security/mfa/setup`, `/enable`, `/disable`, `/recovery-codes` |
| Files | `GET /files/{id}` |
| Teams | `GET`, `POST /teams`; `GET`, `PATCH`, `DELETE /teams/{teamId}`; `POST …/switch`, `/archive`, `/restore`, `/ownership`, `/leave`; `POST`, `DELETE …/logo` |
| Members | `GET`, `POST /teams/{teamId}/members`; `GET`, `PATCH`, `DELETE …/members/{memberId}`; `POST …/suspend`, `/reactivate` |
| Invitations | `GET`, `POST /teams/{teamId}/invitations`; `DELETE …/{invitationId}`; `POST …/{invitationId}/resend` |
| Team roles | `GET`, `POST /teams/{teamId}/roles`; `PATCH`, `DELETE …/roles/{roleId}` |
| Invitation links | `POST /team-invitations/check`, `/accept`, `/reject`, `/register` |
| Invitations to oneself | `GET /team-invitations`; `POST /team-invitations/{invitationId}/accept`, `/reject` |
| Notifications | `GET /notifications`, `/summary`, `/stream`, `/preferences`; `PUT /notifications/preferences`; `POST /notifications/read`, `/unread`, `/archive`, `/restore`, `/delete`, `/read-all` |
| Monitoring | `POST /errors` (public): a fault in a browser. Metrics are not part of the API ([MONITORING.md](MONITORING.md)) |
| Support | `GET /maintenance` (public), `GET`, `PUT /admin/maintenance`; `GET /announcements`, `POST /announcements/{id}/dismiss`; `GET`, `POST /admin/announcements`, `PUT`, `DELETE …/{id}`; `POST /admin/users/{id}/view`, `POST /support/end`; `GET /admin/deleted-teams`, `POST …/{teamId}/restore` |
| Browser notifications | `GET /notifications/push`; `POST …/devices`, `…/refresh`; `DELETE …/devices/{id}` |
| Feature flags | `GET /features` (public), `/teams/{teamId}/features`; `GET`, `POST /admin/features`; `PATCH`, `DELETE /admin/features/{key}`; `GET /admin/feature-targets` |
| Languages | `GET /i18n/languages`, `/i18n/{web,mobile}/{language}` (public); `PUT /profile/language` |
| Wording (`/admin/i18n`) | `GET`, `POST /languages`; `PATCH /languages/{code}`; `GET`, `PUT /translations`; `GET /translations/export`; `POST /translations/reset`, `/import` |
| Message wording | `GET /admin/notification-templates`; `PUT`, `DELETE …/{event}/{channel}`; `POST …/preview`; all take `language` |
| Platform invitations | `POST /auth/invitations/check`, `/accept` |
| Accounts (`/admin/users`) | `GET`, `POST /`; `GET`, `PATCH`, `DELETE /{userId}`; `POST /{userId}/activate`, `/suspend`, `/deactivate`, `/invite`, `/password-reset`, `/confirmation`, `/sign-out`; `POST /bulk`; `GET /{userId}/teams`, `/sessions`, `/activity`; `POST /{userId}/two-step-off`, `/recovery` |
| Deleted accounts (`/admin/deleted-users`) | `GET /`; `POST /{userId}/restore`, `/erase` |
| Roles (`/admin`) | `GET`, `POST /roles`; `GET`, `PATCH`, `DELETE /roles/{roleId}`; `PUT …/permissions`; `GET …/members`; `GET /permissions` |
| Teams (`/admin/teams`) | `GET /`, `/{teamId}`, `/{teamId}/members`, `/{teamId}/roles`; `POST /{teamId}/archive`, `/restore`, `/owner`, `/members`; `DELETE /{teamId}`, `/{teamId}/members/{memberId}` |
| Platform | `GET /admin/audit`, `/admin/audit/export`, `/admin/deliveries`, `/admin/dashboard`; `GET`, `PUT /admin/settings` |
| Search | `GET /search?q=` |
| First-run checklists | `GET /onboarding`, `/teams/{teamId}/onboarding`; `POST …/dismiss` on either |
| Billing | `GET /billing/currencies`, `/billing/plans`, `/billing/states` |
| A team's billing | `GET /teams/{teamId}/billing`, `…/invoices`, `…/invoices/{invoiceId}`, `…/{invoiceId}/pdf`, `…/payments`, `…/credit-notes/{creditNoteId}/pdf`; `POST …/invoices/{invoiceId}/pay`, `…/checkouts/{checkoutId}/check`; `GET`, `PUT …/details`; `GET`, `POST`, `DELETE …/autopay`; `POST …/autopay/check` |
| Billing administration (`/admin/billing`) | `GET /summary`, `/teams`; `GET`, `POST /plans`; `PATCH /plans/{planId}`; `GET`, `POST /subscriptions`; `POST …/{subscriptionId}/cancel`; `GET`, `POST /invoices`; `GET`, `PATCH …/{invoiceId}`; `POST …/issue`, `/cancel`, `/payments`; `GET …/pdf`; `GET /payments`; `POST /payments/{paymentId}/settle`, `/cancel`, `/refund`; `GET`, `POST /coupons`; `PATCH /coupons/{couponId}`; `GET /credit-notes/{creditNoteId}/pdf`; `GET /unapplied`; `POST /unapplied/{checkoutId}/return`; `GET`, `PUT /settings` |
| Payment provider | `POST /billing/{provider}/callback` (public, signed) |

How they behave: [AUTHENTICATION.md](AUTHENTICATION.md), [TEAM_MANAGEMENT.md](TEAM_MANAGEMENT.md),
[NOTIFICATIONS.md](NOTIFICATIONS.md), [BILLING.md](BILLING.md) and [ADMINISTRATION.md](ADMINISTRATION.md).

Billing amounts are whole numbers of the currency's smallest unit (`amountMinor`), and days are `YYYY-MM-DD`. The PDF
addresses answer `application/pdf`, in the language of `?language=` or the reader's. Recording money takes an
`idempotencyKey`.

`GET /search` answers at most five people, teams and invoices each, and only those the caller could open: everything of
a kind with the platform's permission to read it, and otherwise what is in teams where they hold the team's permission.
Fewer than two characters find nothing.

`GET /teams`, members and invitations also take `q` (search) and `status`; members and invitations take `roleId`.
Invoices and payments take `q` and `status`, payments also `kind` and `invoiceId`, and the administrators' lists
`teamId`.

A request with a team's key is answered `429 plan_limit` once the team has used its plan's requests for the month.
Adding something past a plan's limit is answered `409 conflict`, with a message naming the limit.

Two answers can come to any request that needs a sign-in: `503 maintenance` while changes are refused, and, while
viewing the application as someone, `403 view_only` for a change and `401 support_ended` once the view is over. Do not
repeat a request answered `support_ended`.

## Limits on trying

"Caller" is an IPv4 address, or the first 64 bits of an IPv6 one. The numbers are constants beside the code they guard.

| What | Limit |
|---|---|
| Registering | 20 an hour for a caller |
| Starting to view an account | Asks again who the caller is, so counted as confirming a password |
| Reporting a browser fault | 20 per 10 minutes for a caller; 300 a minute in all; 16 kB each |
| Signing in with a password | 50 per 15 minutes for a caller; locked after 5 wrong from one caller, or 30 from anywhere, per account and 15 minutes |
| Leaving for a provider | 60 per 15 minutes for a caller |
| Asking for an email | 20 an hour for a caller; 3 an hour of a kind to one address |
| Following emailed links | 60 per 15 minutes for a caller; 10 passwords an hour for one confirmation |
| Codes to a mobile number | 1 a minute, 5 an hour and 10 a day per number; 20 an hour for a caller |
| Trying such codes | 5 per code; 60 per 15 minutes for a caller |
| Asking for a passkey question | 60 per 15 minutes for a caller. Signing in with one also counts as signing in |
| Before a [CAPTCHA](AUTHENTICATION.md#captcha) is asked | 3 wrong passwords from a caller or 6 for an address in 15 minutes; 3 messages an hour from a caller |
| Second step | 5 per sign-in; 10 per 15 minutes for an account |
| Confirming a password for a change | 10 per 15 minutes |
| Changing address or number | 5 addresses an hour, 10 numbers a day, per account |
| Teams | 20 created, 60 members added an hour per person; 50 invitations an hour per sender, 6 a day to one address; 60 invitation links per 15 minutes for a caller |
| Searching | 120 a minute for each person |

If Redis cannot be asked, limited actions are refused.

## Adding an address

See [DEVELOPMENT_SETUP.md](DEVELOPMENT_SETUP.md#common-changes). Versioning: add to `/api/v1` freely; a change that
would break a client belongs under a new prefix.
