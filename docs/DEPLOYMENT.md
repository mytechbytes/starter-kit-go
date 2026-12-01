# Deployment

One server with Docker, using [`compose.production.yml`](../backend-go/compose.production.yml). Commands here are run
in `backend-go/`, where the settings and `backups/` are kept. For another platform, the same two images and the
variables in [ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md) apply; see
[On another platform](#on-another-platform).

## What runs

```mermaid
flowchart LR
  I[Internet] -->|443, 80| P[proxy: Caddy, HTTPS]
  P --> W[web: nginx, the screens]
  W -->|/api| A[api]
  A --> DB[(postgres)]
  A --> R[(redis)]
  K[worker] --> DB
  K --> R
  K --> M[your mail and SMS services]
  G[migrate, once per start] --> DB
```

| Service | Does | Reachable from outside |
|---|---|---|
| `proxy` | HTTPS; obtains and renews the certificate | Yes, ports 80 and 443 |
| `web` | Serves the application's files, passes `/api` on | No |
| `api` | Answers requests | No |
| `worker` | Sends email and SMS, bills what falls due, removes old records | No |
| `migrate` | Brings the database up to date, then stops | No |
| `postgres`, `redis` | Data; queue, limits and sign-in marks | No: on a network with no way out |

The application's containers run without root rights they do not need, with a read-only filesystem except for uploaded
files, and with no new privileges. Uploaded files are on a volume of the server unless you choose
[object storage](#object-storage).

## You need

- A server with Docker and Compose v2, and `openssl`.
- A domain that points at it, with ports 80 and 443 open. If it has an IPv6 address (`AAAA` record), enable IPv6 for
  Docker and the Compose network, or publish none: otherwise Docker passes IPv6 callers on as one address of its own,
  and they all share each rate limit.
- An SMTP server that offers STARTTLS or TLS. Sign-up, invitations and password links depend on it.
- Optional: a Twilio account or SMS webhook; registrations at Google, Microsoft or Apple.

## First installation

1. Make the settings file. The script fills in new passwords and keys, and refuses to touch an existing file.

   ```bash
   ./scripts/init-production-env.sh
   ```

2. In `.env.production` fill in `APP_DOMAIN`, `APP_ORIGIN` and the mail settings. **Keep a copy of the file somewhere
   safe**: without `ENCRYPTION_KEY`, what is stored encrypted (authenticator secrets, waiting messages) is lost.

3. Start it. This builds the images, sets up the database and waits until everything answers.

   ```bash
   docker compose --env-file .env.production -f compose.production.yml up --build --detach --wait
   ```

4. Make the first administrator. An invitation is emailed; following it, you choose your password.

   ```bash
   docker compose --env-file .env.production -f compose.production.yml run --rm api administrator you@example.com "Your Name"
   ```

5. Check it. Sign in, open **Security → Login history**, and see that the address shown is your own. A private one,
   such as `172.…`, means rate limits count everyone as one caller: see [You need](#you-need) and
   [Behind a proxy of your own](#behind-a-proxy-of-your-own). Then open **Settings → Workspace** (name, support email,
   registration) and, if you bill, **Billing → Plans** and the invoice settings.

   ```bash
   curl --fail https://your-domain/readyz
   ```

There are no sample accounts in production: the program refuses to make them.

### Sign-in providers

Register this redirect address at each provider you use, then set its variables and start again:

```
https://your-domain/api/v1/auth/oauth/google/callback
https://your-domain/api/v1/auth/oauth/microsoft/callback
https://your-domain/api/v1/auth/oauth/apple/callback
```

Details are in [AUTHENTICATION.md](AUTHENTICATION.md). Each needs one manual sign-in to confirm it: automated tests use
stand-ins.

### The administrator command

`server administrator <email> [name]` gives a person the role that can do everything. Use it for the first one, or when
nobody who has it can sign in.

| The address | What happens |
|---|---|
| Has no account | An account is made and invited; the name is needed |
| Has an invited account | It is given the role and sent a new invitation |
| Has an active account with a confirmed address | It is given the role at once |
| Has a registration never confirmed | That registration is removed, and an invitation sent instead |
| Has an account never shown to be its owner's, suspended or deactivated | Refused |

It is written to the audit log. Anyone who can run it controls the installation: protect access to the server.

## Object storage

Keep uploaded files (profile pictures and team logos) in a bucket instead of on the server's disk: they then survive
replacing the server, and several servers need no shared disk. Any service that speaks the S3 protocol should do: Amazon
S3, Cloudflare R2 and others.

1. Make a **private** bucket, and keys that may `GetObject`, `PutObject`, `DeleteObject` and `ListBucket` on it and
   nothing else. Switch on versioning, so that a deleted file can be brought back.
2. In `.env.production` set the `S3_` variables ([ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md#uploaded-files)),
   but not yet `STORAGE_DRIVER`.
3. With files already uploaded, copy them while the application runs:

   ```bash
   docker compose --env-file .env.production -f compose.production.yml run --rm api copy-files to-bucket
   ```

4. Set `STORAGE_DRIVER=s3` and run the `up` command of [First installation](#first-installation) step 3.
5. Run the copy of step 3 again: it brings over what was uploaded between the two steps, and skips the rest. Until then
   those few pictures do not show.
6. Open a profile with a picture. Keep the volume until you are sure.

The command never removes anything. It lists files the application knows of that are in neither place, and ends with an
error if there are any. `copy-files to-folder` goes the other way, to go back.

`/readyz` fails while the bucket cannot be reached with those keys. The browser is never sent to the bucket: the server
reads a file and passes it on to those allowed to see it, so the bucket needs no public access and no CORS rules.

## Several servers

Any number of `api` and `worker` containers may run against one database and one Redis, with files in a bucket or on a
disk they share:

```bash
docker compose --env-file .env.production -f compose.production.yml up --detach --wait --scale api=2 --scale worker=2
```

The web server sends requests to each in turn. Sign-ins, limits, live notifications, feature flags, maintenance mode and
changed wording are common to all; a switch made on one is read by the others at once, and within 15 seconds if Redis
was away just then. All of them run on this one machine: spreading across machines needs a load balancer and a database
and Redis they can all reach, which this Compose file does not set up. `make e2e-two` runs the browser tests against two.

## Changing the encryption key

Do this if `ENCRYPTION_KEY` may have been seen, or as often as your policy asks. Nobody is signed out and two-step
verification keeps working.

1. Take a backup, and keep the old key with it: restoring that backup needs it.
2. Make a key: `openssl rand -hex 32`.
3. In `.env.production` add the **new** key to `ENCRYPTION_OTHER_KEYS` and start again (the `up` command). Every server
   and worker can now read what either key protects. With one server and one worker you may go straight to step 4.
4. Swap them: the new key in `ENCRYPTION_KEY`, the old one in `ENCRYPTION_OTHER_KEYS`. Start again.
5. Move what is stored to the new key:

   ```bash
   docker compose --env-file .env.production -f compose.production.yml run --rm api reencrypt
   ```

   It says how many values it moved and lists any that no key opens. It can be run again.
6. When it ends without an error, and at least ten minutes after step 4 (a two-step set-up half done is kept that long),
   empty `ENCRYPTION_OTHER_KEYS` and start again.

A key that leaked also exposes whatever copies of the database were taken while it protected them: re-encrypting does not
take that back. Consider having people set up two-step verification again.

## Updating

1. Take a backup.
2. Get the new version.
3. Run the `up` command of step 3 again. `migrate` runs first; the new `api` starts only if it succeeds.

People who have the application open should reload it afterwards: parts of the old screens that they had not yet
opened are no longer served.

Migrations 13 to 15 add languages, account recovery and deleted-account handling. Migration 13 changes any profile or
setting in a language other than English or Hindi to English. Migration 16 adds feature flags; everything starts on.
Run the new `worker` too: it sends role notices and pauses billing while it is switched off. Migration 17 adds
maintenance mode, announcements, viewing as a user and browser notifications ([SUPPORT.md](SUPPORT.md)); notifications
stay off until a key is set. Migration 18 adds API keys and webhooks ([INTEGRATIONS.md](INTEGRATIONS.md)), on for team
owners and administrators: switch the feature `integrations` off if you do not want them. The `worker` sends webhooks,
so it needs a way out to the internet. Migration 19 adds online payments and plan limits; both stay off until Razorpay
keys are set ([BILLING.md](BILLING.md#setting-it-up)) or limits are entered. With payments on, the server and the worker
call `api.razorpay.com`, and Razorpay must reach the callback address. Migration 20 adds
[passkeys](AUTHENTICATION.md#passkeys), on wherever the application is reached by a host name: switch the feature
`passkey_sign_in` off if you do not want them. Migration 21 adds first-run checklists. Migrations 22 to 26 add trials,
coupons, credit notes, [GST](BILLING.md#tax), storage and request limits, flags for some teams and
[automatic payment](BILLING.md#automatic-payment). Trials, coupons and limits do nothing until entered, and tax stays
one rate until changed; automatic payment is off without `RAZORPAY_RECURRING=true`. **One change needs no switch:**
moving a team to another plan now credits what is left of the old period. Their down migrations refuse once they hold
data. With a [CAPTCHA](AUTHENTICATION.md#captcha) set up, the server calls
`challenges.cloudflare.com` and browsers load its script.

To warn people before an update, publish an announcement. To stop changes meanwhile, switch maintenance mode on: the
server still restarts, so there is a short gap whatever the switch says.

**Going back.** If the new version added no migration, start the old one. If it did, either undo those migrations with
the new image and start the old version, or restore the backup. `... run --rm migrate migrate down 1` undoes the newest
migration of the core, and `down 1 billing` that module's: once for each migration the new version added, which `migrate
version` before and after the update shows. This drops what they added.

## Backups

```bash
./scripts/backup.sh
```

It saves the database and the uploaded files to `backups/<time>/` while the application runs. **With object storage the
files are not in it**: keep versions or a copy of the bucket with your provider, and restore it to the same time. Run it on a schedule, copy
the folders off the server, and keep `.env.production` apart from them. Redis is not saved, and losing it loses no
records: sign-ins half done start again, limits start over, and the worker queues waiting messages again. A session
ended in the ten minutes before is accepted until its access token runs out.

To put a backup in place of what is there, which **replaces everything**:

```bash
./scripts/restore.sh backups/20260101T000000Z --replace-everything
```

Both files are read through before anything is removed. Try a restore on a spare machine before you need one.

A restore also brings back sign-ins, passwords and roles as they were when the backup was taken. If you restore because
of a break-in, end every session straight afterwards:

```bash
docker compose --env-file .env.production -f compose.production.yml exec postgres psql -U app -d app -c "UPDATE user_sessions SET revoked_at = now(), revoke_reason = 'revoked' WHERE revoked_at IS NULL"
```

## Watching it

| What | Where |
|---|---|
| Is the process alive | `GET /healthz` |
| Can it serve: database, its version, cache, file storage | `GET /readyz`, `503` if not |
| Worker and message queue | Dashboard → System health |
| Logs | `docker compose ... logs`, one JSON object per line; each request has an id, also sent as `X-Request-ID` |

Alert on `/readyz`, on lines with `"level":"ERROR"`, and on the worker being absent. Logs hold caller addresses but no
bodies, query strings, passwords or codes.

For metrics, error tracking, traces and example alert rules, see [MONITORING.md](MONITORING.md). Metrics are answered
inside the installation and not published; error tracking and traces are off until named in `.env.production`.

## Old records

The worker removes once a day what is no longer of use:

| What | Kept |
|---|---|
| Records of codes sent to mobile numbers | 30 days |
| Used, withdrawn or expired links (confirm, reset, platform invitation) | 30 days after they ran out |
| Ended sessions, with their keys | 90 days after they ran out |
| Records of messages sent or given up | 90 days |
| Answered or cancelled team invitations | 180 days |
| Records of webhook deliveries | 30 days |
| Sign-in history | 1 year |
| Notifications | 1 year |
| Audit log, invoices, payments, consents | For good |

The periods are in `backend-go/internal/app/retention.go`. Check them against what your law and your privacy text promise.

## Secrets

| Secret | Changing it |
|---|---|
| `AUTH_SECRET` | Safe if disclosed: access tokens stop working and renew themselves; recovery codes and codes waiting stop working; failed-sign-in counts and the link between past attempts and addresses start over |
| `ENCRYPTION_KEY` | Only [as above](#changing-the-encryption-key): replacing it without keeping the old one loses what it protects |
| `S3_SECRET_ACCESS_KEY` | Make a new key at the provider, change the file, start again, remove the old one |
| `WEB_PUSH_PRIVATE_KEY` | Safe if disclosed or lost, but every browser must be turned on again |
| `APP_DB_PASSWORD` | Change it in the database (`ALTER ROLE`) and in the file, then start again |
| `REDIS_PASSWORD` | Change the file, then start again |
| `POSTGRES_PASSWORD` | Change it in the database and in the file |

## Behind a proxy of your own

If a load balancer or CDN ends HTTPS in front of the server:

- Set `EXTRA_TRUSTED_PROXY` to its address range, so that rate limits and the audit log see callers' addresses and not
  its own.
- Either let it reach `web` and remove `proxy`, or keep `proxy` and tell Caddy to trust it (`trusted_proxies` in the
  [Caddyfile](../backend-go/deploy/Caddyfile)).
- `/api/v1/notifications/stream` is a long-lived response: switch buffering off for it and allow idle periods of a
  minute or more.

Confirm afterwards that the audit log shows your own address.

## On another platform

- Images: `backend-go/` (one program: `serve`, `worker`, `migrate up`, `administrator`, `healthcheck`) and `frontend/`
  (nginx; `API_UPSTREAM` says where the API is).
- The screens and `/api` must share one origin.
- Run `migrate up` before each new version, as the database's owner. Give the application another account and name it in
  `DATABASE_APP_ROLE` for `migrate`, which then grants it its rights. Make that account once:

  ```sql
  CREATE ROLE starterkit_app LOGIN PASSWORD '…' NOSUPERUSER NOCREATEDB NOCREATEROLE;
  ```

- The first migration creates the `pg_trgm` extension; a managed database may need it allowed.
- Use `sslmode=verify-full` and `rediss://` where the database or cache is across a network.
- Uploaded files are on a local disk (`STORAGE_PATH`) or in a bucket (`STORAGE_DRIVER=s3`). Several API instances
  need the bucket, or a disk they share.
- Any number of API instances and workers may run.

## Before going live

- [ ] Replace the terms and privacy pages, which are placeholders, and set their versions in the workspace settings.
- [ ] Have the Hindi wording reviewed by a native speaker, or switch Hindi off under Languages.
- [ ] Decide who holds `users.user.recover` and how they check who is asking, and how long deleted accounts are kept
      before being erased.
- [ ] Send a real sign-up, password reset and invitation through your mail service; set SPF, DKIM and DMARC.
- [ ] Sign in once with each provider and SMS service you configured.
- [ ] Limit `SMS_ALLOWED_COUNTRIES`, and set a spending limit at the SMS provider.
- [ ] Have something watch it: [MONITORING.md](MONITORING.md). Force a fault and see it arrive.
- [ ] Take a backup and restore it somewhere else.
- [ ] Read [SECURITY.md](SECURITY.md#what-is-left-to-you).
