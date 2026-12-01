# Authentication

Registration, every way of signing in, passkeys, two-step verification, the CAPTCHA, recovery, sessions and changes to
one's own account.
Code: `backend-go/internal/modules/auth` (who someone is), `security` (sessions, history, two-step verification),
`notifications` (the messages). Screens: `frontend/src/features/auth` and `features/security`.

## Ways in

| Way | Join | Sign in | Offered when |
|---|---|---|---|
| Email and password | `/register` | `/sign-in` | always |
| Mobile number and code | either screen; details asked afterwards | `/sign-in?method=mobile` | an SMS provider is configured |
| Google, Microsoft, Apple | either screen; details asked afterwards | the same button | that provider's credentials are configured |
| [Passkey](#passkeys) | added afterwards, under Settings → Security | `/sign-in` | the application is reached by a host name |

`GET /api/v1/auth/config` tells the screens what to offer. Every way ends in one function, `completeSignIn`, which
refuses disabled accounts, asks for the second step where it is on, opens the session and records the sign-in.

Signing in with a provider, with a mobile number and with passkeys can each be switched off for everyone
([FEATURE_FLAGS.md](FEATURE_FLAGS.md)).

## Email registration

1. The account is made **pending** and a link is emailed (24 hours, one use).
2. Following the link asks for the password chosen. The account becomes active, gets a personal team, and the person is
   signed in.

The answer is the same for every address. If the address already has an account, its owner receives a message instead.

**Why the link asks for the password.** Otherwise someone could register another person's address, wait for the owner to
click "confirm", and then sign in to the owner's account. A newer registration replaces an unconfirmed one, and each
confirmation needs both the inbox and the password that goes with the latest link. An owner who did not choose that
password uses "forgot password", which takes the account over.

With **Require email verification** off, the account is active at once and a taken address is reported on the form.
That setting therefore reveals which addresses are registered.

Someone invited to a team whose address has no account creates one on the invitation page: the address is the
invitation's and counts as confirmed. The registration settings apply. See
[TEAM_MANAGEMENT.md](TEAM_MANAGEMENT.md#joining).

## Passwords

- Argon2id (64 MiB, 3 passes), 8 to 128 characters. The strength meter is a hint; only length is enforced.
- Wrong password and unknown address get the same answer in about the same time.
- 5 failures from one network address for one email lock that pair for 15 minutes; 30 failures for one email from
  anywhere lock it for 15 minutes. Unknown addresses lock the same way.
- A disabled or unconfirmed account is named as such only to someone who gave the right password.

## Forgotten password

A link for one hour, one use; a newer one replaces it. Resetting ends **every** session, confirms the address, activates
a pending account, lifts the lock and emails a notice. If the address had never been confirmed, connected providers and
the mobile number are removed too, as someone else may have added them.

## Mobile codes

| Rule | Value |
|---|---|
| Code | 6 random digits, kept only as a keyed hash in Redis |
| Lifetime | 5 minutes |
| Tries | 5, then a new code is needed |
| Resend | after 60 seconds |
| Per number | 5 an hour, 10 a day |
| Per network address | 20 requests an hour, 60 tries in 15 minutes |
| Countries | `SMS_ALLOWED_COUNTRIES` |

Asking for a code behaves the same for known and unknown numbers. Only whoever receives the code learns whether there is
an account. `otp_verifications` keeps a record of requests without the codes.

An email address typed while joining by mobile is not put on the account. A link is sent to it, and it is attached when
the person follows the link **while signed in** to that account. If the address belongs to another account, that owner
is told and nothing is attached.

## Social sign-in

Authorization code flow with PKCE, `state` and `nonce`. The visit is stored in Redis for 10 minutes, used once, and
bound to the browser by a cookie. The identity token's signature, audience, expiry, nonce and issuer are checked.
A person is identified by issuer and subject, never by email.

| What the provider's answer matches | Result |
|---|---|
| A connected identity | Signed in |
| No identity, but an account with the same email | **Link required**: sign in to that account to connect |
| Nothing | Finish registration: accept the terms, complete details |

An email address never connects accounts by itself. The person signs in to the existing account (password, code or
another provider) on `/link-account`; only then is the identity attached, and a notice is emailed. An unconfirmed
registration has no proved owner: a provider that vouches for the address replaces it.

A provider's address is trusted only if it vouches for it. For Microsoft that means the optional `xms_edov` claim, as a
tenant administrator can put any address in `email`.

A signed-in person connects and disconnects providers under Security.

### Setting up a provider

Register this redirect address: `APP_ORIGIN/api/v1/auth/oauth/<google|microsoft|apple>/callback`.

| Provider | Where | Variables | Notes |
|---|---|---|---|
| Google | Google Cloud console, OAuth client of type "Web application" | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | `http://localhost` redirect addresses work |
| Microsoft | Entra admin center, App registrations | `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET`, `MICROSOFT_TENANT` | Add the optional claims `email` and `xms_edov` to the ID token. With `common`, work and personal accounts may sign in |
| Apple | Apple Developer: Services ID and a Sign in with Apple key | `APPLE_CLIENT_ID` (the Services ID), `APPLE_TEAM_ID`, `APPLE_KEY_ID`, `APPLE_PRIVATE_KEY` | Needs an `https` domain; `localhost` is refused. The `.p8` file goes in base64. Apple sends the name only the first time |

Restart the API after changing them. To add another provider, add a constructor in
`modules/auth/providers`, its name to `security.Method`, and a migration widening the `provider` and `auth_method`
checks.

## Two-step verification

A code from an authenticator app (TOTP: 6 digits, 30 seconds, one step of clock difference allowed), with ten one-time
recovery codes.

| Step | What happens |
|---|---|
| Set up | Asks for proof (below). Shows a QR code and key; nothing is on yet. Expires after 10 minutes |
| Turn on | A code from the app shows it works. Recovery codes are shown **once**; other devices are signed out |
| Sign in | After **any** first step (password, mobile code, provider) the answer is `mfa_required`; no session exists until a code is given on `/two-factor` |
| Turn off, new codes | Proof **and** a code |

- A code works once, even within its 30 seconds. Recovery codes ignore case, spaces and hyphens.
- 5 tries for each sign-in, 10 for an account in 15 minutes.
- The secret is encrypted with `ENCRYPTION_KEY`; recovery codes are stored as keyed hashes (from `AUTH_SECRET`).
- Resetting a password does **not** turn it off. For someone who has lost both the app and the codes, an administrator
  turns it off ([ADMINISTRATION.md](ADMINISTRATION.md#someone-locked-out)). The same page moves the account of someone
  who can no longer reach their address: the link opens `/verify-email`, takes a new password and signs them in.

## Passkeys

WebAuthn credentials kept by the person's device or password manager, which unlocks them by fingerprint, face or PIN.
The server holds only what checks their answers. The protocol and cryptography are
[go-webauthn](https://github.com/go-webauthn/webauthn)'s, behind `platform/passkey`.

| | |
|---|---|
| Add | Settings → Security. Proof, then the browser makes it. A name of the person's choosing; at most 10 |
| Sign in | "Sign in with a passkey", with no address typed. **No second step is asked**: the device must report that it verified its user |
| Second step | Where two-step verification is on, after a password or other first step a passkey can be used instead of a code |
| Remove | Proof. Refused if it is the only way to sign in |
| Told | The owner, in the application and by email, when one is added or removed |

- Every ceremony requires user verification; an answer without it is refused. The question is used once and lasts 5
  minutes. The handle stored on the device is the account's id, nothing personal.
- A passkey counting backwards, as a copy would, is refused and recorded. Synced passkeys usually report no count.
- No attestation is asked: the make of the device is not checked.
- Recovery by an administrator, and a password reset of an account whose address was never confirmed, remove passkeys
  with the other ways in. An ordinary password reset does not: if someone may have added one, remove it under Security.
- Passkeys belong to the **host name** of `APP_ORIGIN`. Browsers offer them over https, or on `localhost`, never to a
  bare network address. **Moving the application to another domain makes every passkey unusable**: people need another
  way in.
- Administrators cannot see or remove another person's passkeys, except through recovery or deleting the account.

## CAPTCHA

[Cloudflare Turnstile](https://developers.cloudflare.com/turnstile/), off unless both keys are set
([ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md#captcha)).

| Asked | When |
|---|---|
| Joining by email | Always |
| Signing in by password | After 3 wrong passwords from one network, or 6 for one address from anywhere, in 15 minutes |
| Password and confirmation links, mobile codes | After 3 requests from one network in an hour |

- The server answers `403 captcha_required`; the screen shows the widget and sends its answer as `captchaToken`. Each
  answer is checked once, for the form it was given on, and (in production) for this host name.
- A right password does not lift the network's count: knowing one password excuses no guesses at others.
- **If Cloudflare cannot be asked, the request is refused** (`502 provider_unavailable`). During an outage nobody joins
  by email, and those already asked wait.
- Not asked: signing in with a passkey or provider, joining from an invitation (the link is proof), and requests made
  with an API key. The ordinary [limits](API_DOCUMENTATION.md#limits-on-trying) apply as before.
- Cloudflare's script runs on the forms that ask, and receives what it needs to judge a visitor. Say so in your privacy
  text. The pages' security policy allows it only where a key is configured.

## Changing one's account

**Proof.** Before a sensitive change the server asks that the person at the keyboard is the account's: the current
password, or, for an account without one, a sign-in less than 10 minutes old (otherwise `reauthentication_required`).
10 password tries in 15 minutes.

| Change | Rules |
|---|---|
| Password | Proof. A first password needs a confirmed email address. Other devices are signed out; a notice is emailed |
| Email | Proof. A link goes to the **new** address and nothing changes until it is followed while signed in to the account. Then other devices are signed out, old password links stop working and the old address is told. An address used by another account gets the same answer; its owner is told |
| Mobile number | Proof, then a code to the new number (a separate kind of code from signing in). A number in use is refused only after the code, so only its holder learns that |
| Remove number or passkey, disconnect provider | Proof. Refused if it is the only way to sign in |
| Connect provider | Proof, then the provider's own sign-in |
| Deactivate | Proof. Nothing is deleted; an administrator can enable the account again |
| Delete | Proof. See below |

Deactivating or deleting is refused for the only holder of a locked platform role (the last Super Administrator) and
for the owner of a team that has other members, until they
[hand it on](TEAM_MANAGEMENT.md#teams).

**Deleting** removes credentials, passkeys, connected providers, two-step settings, sessions, sign-in history, links, code
records, queued and sent message records, the picture and personal details; removes memberships; and deletes teams
nobody else belongs to. The address and number become free. The account's id remains, with the name "Deleted user",
for the audit trail, which is not rewritten and still holds the network addresses it recorded. Accepted terms are kept
without the address they came from.

## Sessions

| | |
|---|---|
| Access token | HS256 JWT, 10 minutes (less if the idle timeout is shorter); user and session id only |
| Refresh token | 256 random bits, stored hashed, replaced at every use |
| Cookies | `HttpOnly`, `SameSite=Lax`; `Secure` and `__Secure-` prefix over https. Refresh goes only to `/api/v1/auth` |
| Remember me | 30 days, persistent cookies, no idle timeout |
| Otherwise | Until the browser closes, at most 24 hours, ended after the platform's idle timeout (60 minutes by default) |

- A replaced refresh token used again after 10 seconds ends the session. Within 10 seconds it is taken for two tabs
  and gets a new access token only.
- Ending a session applies at once: it is marked in Redis, and if Redis cannot be asked the database is.
- A session ends when the account is suspended, deactivated or deleted.
- `POST /auth/logout` ends this device's session; `POST /auth/logout-all` ends all.
- Security lists each running session with its browser, system, network address and last use, and can end any one.
- A **support view** is a session of an account that names who is looking. It is not listed there, lasts 30 minutes at
  most and changes nothing ([SUPPORT.md](SUPPORT.md#viewing-the-application-as-someone)).
- Security also shows every sign-in attempt on the account and the changes made to it.
- The web application renews tokens by itself: on a `401` it asks `/auth/refresh` once and repeats the request.

## Messages

Changes to how an account signs in are told to its owner in the application and by email, as are a sign-in from a
browser and system the account has not used before and a session ended because its key was used twice. See
[NOTIFICATIONS.md](NOTIFICATIONS.md).

Services store a message in the same transaction as the change, encrypted. The worker sends it and erases the content.
Failures are retried after 30 seconds, 2, 10 and 30 minutes, then given up. A message whose link or code has expired is
not sent. A sweep every 15 seconds sends anything that never reached the queue.

SMS gateways implement `sms.Sender`: `twilio`, `webhook` (posts `{"to","message"}` with a bearer token) and, outside
production, `mailpit`, which turns the text into an email to `<number>@sms.test`.

## Limits and things to know

- Rate limits are constants in `modules/auth/auth.go`, `phone.go`, `challenge.go` and `account.go`
  ([list](API_DOCUMENTATION.md#limits-on-trying)). A caller is an IPv4 address or an IPv6 `/64`. If Redis is
  unavailable, sign-in is refused.
- Where to go after signing in is only ever an address of the application: both sides refuse anything a browser could
  read as another site.
- If Redis loses its data, a session ended in the previous 10 minutes is accepted until its access token expires.
- Someone controlling a Microsoft tenant can learn that an address is registered, through the link-required screen.
- Changing `AUTH_SECRET` invalidates access tokens (sessions renew them), waiting codes **and recovery codes**.
  Changing `ENCRYPTION_KEY` makes queued messages and authenticator secrets unreadable: two-step users could not sign in.
- An account an administrator adds is taken up from an emailed link (`/accept-invitation`): it works once, for 7 days,
  also with registration closed, and asks for a name, a password and the terms
  ([ADMINISTRATION.md](ADMINISTRATION.md#adding-someone)).

## Testing

`go test ./...` covers each flow against real PostgreSQL and Redis, with a stand-in identity provider for all three
(`internal/app/provider_stand_in_test.go`). `make e2e` runs registration, recovery, sessions, mobile joining,
two-step verification, contact changes and deletion in a real browser, on a temporary stack whose messages go to
Mailpit. **Real providers and gateways need one manual check each once configured.**
