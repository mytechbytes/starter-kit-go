# Security

What protects the application, what the review before release found, and what remains yours to do. How each part works
is in [AUTHENTICATION.md](AUTHENTICATION.md), [AUTHORIZATION_RBAC.md](AUTHORIZATION_RBAC.md) and
[ARCHITECTURE.md](ARCHITECTURE.md).

## What protects it

| Concern | Measure | Held by |
|---|---|---|
| Passwords | Argon2id, a few at a time so that a flood cannot exhaust memory | `platform/security` tests |
| Sessions | `HttpOnly`, `Secure`, `SameSite` cookies; nothing in browser storage; refresh tokens work once, and reuse ends the session | `auth_test.go`, `rules.test.ts` |
| Guessing | Limits by caller and by account ([list](API_DOCUMENTATION.md#limits-on-trying)); refused if Redis cannot be asked | `auth_test.go`, `second_step_test.go`, `phone_test.go` |
| Who exists | The same answer for known and unknown addresses at sign-in, registration and recovery | `auth_test.go` |
| Sign-in required | Every address needs it unless listed as open, one by one | `hardening_test.go` walks every route |
| Permissions | Declared per route, asked again inside the change; nobody grants or overrules more than they hold | `admin_test.go`, `teams_test.go` |
| Team isolation | Active membership of the team in the address; queries name the team; the database refuses cross-team roles | `teams_test.go`, `schema_test.go` |
| Other sites | `SameSite`, `Origin` and a required header; two exceptions: an identity provider's post, guarded by state and cookie, and a payment provider's, guarded by its signature. A request carrying an API key is judged by the key alone and uses no cookie | `hardening_test.go` walks every change |
| Providers | PKCE, state, nonce, issuer and audience checks; no linking by email alone | `social_test.go` |
| Injection | Parameters only; list order and filters come from tables in the program | Review |
| Scripts in pages | React escaping; no raw HTML; a Content-Security-Policy that allows the application's own files only, and Cloudflare's script where the CAPTCHA is set up | `rules.test.ts`, browser tests watch for violations |
| Helping the locked out | A permission of its own, rank, proof of who the administrator is, a notice to the owner, and a sign-in cancels a recovery | `assisted_test.go` |
| Erasing an account | Permission, rank and proof | `administration_gaps_test.go` |
| Exported files | Spreadsheet formulas neutralised; exports recorded | `administration_gaps_test.go` |
| Viewing as someone | A permission of its own held by the Super Administrator, rank, proof, a reason the person reads; read-only and time-limited, checked again at every request; recorded | `support_view_test.go` |
| Maintenance mode | Refused by the server for every change but signing in and out | `module_maintenance_test.go` |
| Pushed notifications | Encrypted for the one browser; `https` only, no redirects, no private addresses; stopped with the sign-in | `platform/push`, `push_test.go` |
| API keys | Only a hash is kept; one team; chosen permissions, never more than the maker holds now; only listed addresses; expiry, revocation, a limit each, and a limit on refused keys; recorded | `module_integrations_keys_test.go` |
| Webhooks | Signed; secrets encrypted; `https` to public addresses only, checked again when connecting, no redirects; no names or addresses in what is sent; stops when whoever set it up loses the right; adding one asks for the password | `module_integrations_webhooks_test.go`, `platform/outbound` |
| Online payments | Payment details stay with the provider; no third-party script; callbacks verified by signature and counted once; the browser's word never taken; nothing paid twice or refunded twice by a repeat; the provider's address fixed in production | `module_billing_online_test.go`, `modules/billing/gateway` |
| Automatic payment | The card is given to Razorpay on its page; no card number reaches the application; the team chooses the most charged at once; only plan invoices; one worker asks for a charge's money, and only Razorpay's answer to being asked counts; the card is forgotten when stopped or the team ends | `module_billing_autopay_test.go` (stand-in only) |
| Credit and discounts | Issued credit notes cannot be rewritten or deleted; the database refuses to give back the same money as credit and as a refund | `module_billing_plans_test.go` |
| Plan limits | Refused by the server in the transaction that adds, wherever it comes from | `module_billing_limits_test.go`, `module_billing_plans_test.go` |
| Passkeys | Standard library for WebAuthn; user verification required; questions single-use and short-lived; origin and host checked; a backwards count refused; adding and removing need proof and are announced | `passkeys_test.go`, browser test with a virtual authenticator |
| Programs filling forms | A CAPTCHA, where set up, on joining and after repeated tries; checked by the server, for the form it was made for; refused if it cannot be checked | `captcha_test.go`, `platform/captcha` |
| Switched-off features | Refused by the server, not only hidden; only the Super Administrator switches, by default; recorded | `features_test.go` |
| What leaves for watching | Error reports carry no account or caller and are scrubbed; spans and metric labels hold names, not values; metrics on a port of their own | `report`, `tracing`, `metrics` tests |
| Uploads | Pictures are decoded and written anew; size and pixel limits; random names; served only to those who may see them | `profile_test.go` |
| Stored secrets | Tokens and codes hashed; authenticator secrets, waiting messages, browser subscriptions and webhook signing secrets encrypted; the key can be changed without losing them | `secrets` tests, `key_rotation_test.go`, review |
| Files in object storage | A private bucket; the server reads and passes on to those allowed; signed requests, `https` in production, no redirects followed | `platform/storage` |
| Audit | Every change recorded; the database refuses to alter or remove entries, and the running application lacks the rights to switch that off | `schema_test.go`, `hardening_test.go` |
| Money | Issued invoices and payments cannot be rewritten or deleted; the same payment sent twice counts once | `module_billing_test.go` |
| Configuration | The server refuses to start in production without https, encrypted mail and real SMS | `config_test.go` |
| Containers | No added rights, read-only filesystems for the application, database and cache unreachable from outside | [DEPLOYMENT.md](DEPLOYMENT.md) |

## The review before release

A review of the code by its authors, on 28 November 2026. It was not an independent audit or a penetration test.
What was added on 29 November 2026 (languages, account recovery, deleted accounts, administration of team members,
sent messages, audit export) came after it.

| Found | How serious | Now |
|---|---|---|
| A link such as `/sign-in?next=%2F%09%2Fother.example` sent a person to another site after signing in: browsers drop tabs from addresses | Medium | Fixed: no control character or backslash is accepted. `auth.test.tsx` |
| Limits counted every IPv6 address apart, so a caller could change address within their own network and keep trying | Medium | Fixed: counted by the first 64 bits. `hardening_test.go` |
| A signed-in person could have codes sent to any number of other people's phones, limited only per number and caller | Low to medium (cost) | Fixed: 10 a day per account. `hardening_test.go` |
| The application connected to the database as the owner of its tables, and so could have removed the audit log's safeguard | Hardening | Fixed in production: a limited account. All server tests run as it |
| Records of sign-ins, links and messages were kept for ever | Privacy | Fixed: removed after set periods ([DEPLOYMENT.md](DEPLOYMENT.md#old-records)) |

### Dependencies

- Web packages that are shipped: no known weaknesses (`npm audit --omit=dev`).
- Development tools: the four moderate advisories found then (`minimatch`, reached through the `shadcn` command-line
  tool) were removed on 29 November 2026 with `npm audit fix`; `npm audit` then reported none.
- Go: a `govulncheck` scan on 28 November 2026 found four weaknesses it considers reachable. All were answered by the
  upgrade below, and the project's owner reported a repeat scan the same day as clean.

  | Report | Where | Upgraded to |
  |---|---|---|
  | GO-2026-6859, crash in the HTTP server | `net/http`, Go 1.27.2 | Go 1.27.4 |
  | GO-2026-6809, compromised intermediate certificates trusted | `crypto/x509`, Go 1.27.2 | Go 1.27.4 |
  | GO-2026-6865, panic on malformed compressed data | `klauspost/compress` 1.18.7, used by tests only | 1.20.2 |
  | GO-2026-6974, attribute length limit bypass | `go.opentelemetry.io/otel` 1.44.0, used by tests only | 1.47.0 |

  The scan also noted one weakness in an imported package that the code does not call. Repeat it before release, and
  regularly:

  ```bash
  cd backend-go && GOTOOLCHAIN=go1.27.4 go run golang.org/x/vuln/cmd/govulncheck@latest ./...
  ```

## Accepted, and why

| Behaviour | Why it stays |
|---|---|
| Someone who may view accounts sees their private information | That is what support viewing is for; few hold it, the person is told, and it is recorded |
| A webhook can be sent to any public address a team chooses | That is what webhooks are for; who may set them up is a permission, the body holds ids and amounts only, and what the receiver answers is not kept |
| A pushed notification can show on a locked screen | People turn it on per device, and can choose which news |
| An administrator who may recover accounts can move a lower-ranked person's account to an address of their own | That is what recovery is; it is permitted, proven, recorded and announced to the owner |
| A stranger can hold an account's password sign-in locked for a while by failing 30 times from many places | The alternative is unlimited guessing. A password reset lifts it, and other ways of signing in work |
| With email confirmation switched off, registration says when an address is taken | There is no other way to answer. Confirmation is on by default |
| Under a flood of sign-ins, answers slow down | Hashing is bounded to protect memory. Put request limiting in front if you are a target |
| Someone who may view people, teams or invoices finds them by searching too | The search shows nothing its pages would not, and is limited to 120 a minute |
| Downloading one's data and invoice PDFs is not separately limited | Needs a sign-in; add a limit if it is abused |
| No CAPTCHA unless configured, and no web application firewall | Choose them for your own traffic |
| Database and cache traffic is unencrypted inside the Compose network | The network has no way out. Use TLS across real networks |
| The API description is public | It describes nothing a user of the application cannot see |
| Anyone can report a browser fault | A page that fails before sign-in must be able to. Bounded in size and rate, scrubbed, and marked as from a browser; someone could still send false ones |
| Metrics have no sign-in | Their port is not published. Do not publish it |
| Scrubbing of error reports is by pattern | Names and unusual personal data in a message can pass. Choose the service accordingly |

## What is left to you

- With object storage: keep the bucket private, give its keys no more than the four rights, and switch on versioning.
- Repeat the Go dependency scan above, and watch for updates to Go, the images and the packages. Monitoring added
  Go modules (Prometheus, OpenTelemetry) after the last scan, and passkeys added more (go-webauthn and its own).
- Have someone independent test it before it holds data that matters.
- Make test payments and refunds with your Razorpay test keys, and watch the callbacks arrive, before using live keys.
  Automatic payment has never reached Razorpay: try it end to end before switching it on
  ([BILLING.md](BILLING.md#automatic-payment)).
- Have an accountant check the invoices, credit notes and tax ([BILLING.md](BILLING.md#tax)).
- Add and use a passkey on the devices your people have, and try the CAPTCHA with your own Turnstile keys.
- Try each configured provider and mail and SMS service live, and browser notifications in real browsers.
- Decide who may view accounts, and say in your privacy text that support staff may.
- Replace the placeholder terms and privacy texts, and check the retention periods against them.
- Protect the server, `.env.production` and the backups, which hold everyone's data.
- Decide how an administrator checks who someone is before turning off their two-step verification or moving their
  account ([ADMINISTRATION.md](ADMINISTRATION.md#someone-locked-out)). Give `users.user.recover` to few.
- Send logs somewhere they are kept and alerted on, and set up error tracking and alerts
  ([MONITORING.md](MONITORING.md)).
