# Environment variables

The server and the worker take the same variables, check them when they start and list every problem at once. The
settings files, and the scripts that make them, are in `backend-go/`.

## Server

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `APP_ENV` | | `production` | `development`, `test` or `production`. Production requires an `https` origin, sends HSTS, and refuses seeding and removing all tables |
| `APP_ORIGIN` | yes | | The web application's origin, such as `https://app.example.com`. Changes from other origins are refused |
| `DATABASE_URL` | yes | | PostgreSQL address |
| `REDIS_URL` | yes | | Redis address (`rediss://` for TLS) |
| `HTTP_ADDR` | | `:8080` | Where to listen |
| `LOG_LEVEL` | | `info` | `debug`, `info`, `warn`, `error`. Health requests are logged at `debug` |
| `TRUSTED_PROXIES` | | none | Comma-separated address ranges whose `X-Forwarded-For` is believed. List every proxy between browser and server; with none, the header is ignored |
| `SHUTDOWN_TIMEOUT` | | `15s` | Time allowed for requests in progress when stopping |
| `SEED_PASSWORD` | `seed` only | | Password of the sample accounts, 8 to 128 characters |
| `DATABASE_APP_ROLE` | | none | For `migrate up`, which then connects as the tables' owner: the database account the application runs as, given its rights and no more. The account must exist |
| `AUTH_SECRET` | yes | | At least 32 characters. Signs access tokens; hashes codes and identifiers. The same on every instance |
| `ENCRYPTION_KEY` | yes | | 64 hexadecimal characters. Encrypts queued messages, authenticator secrets, browser subscriptions and webhook signing secrets. Keep a copy |
| `ENCRYPTION_OTHER_KEYS` | | empty | Only [while changing the key](DEPLOYMENT.md#changing-the-encryption-key): further keys, comma-separated, that can still open what is stored |

| `WEBHOOKS_ALLOW_PRIVATE` | | `false` | `true` lets webhooks call `http` and private addresses, to [try a receiver](INTEGRATIONS.md#which-addresses-are-accepted) in development. Refused in production. The server and the worker need the same |

## Uploaded files

The server, the worker and `copy-files` ([DEPLOYMENT.md](DEPLOYMENT.md#object-storage)). The `S3_` variables may be set
before `STORAGE_DRIVER` is, for copying.

| Variable | Default | Meaning |
|---|---|---|
| `STORAGE_DRIVER` | `local` | `local`: a folder. `s3`: a bucket |
| `STORAGE_PATH` | `./data/uploads`; `/data` in the container | The folder. Several server instances must share it. Back it up with the database |
| `S3_REGION` | | Needed with a bucket, such as `eu-west-1`; services without regions say what to put, often `auto` |
| `S3_BUCKET` | | Needed with a bucket |
| `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY` | | Needed with a bucket |
| `S3_ENDPOINT` | Amazon S3 in the region | The service's address, without a path; `https` in production |
| `S3_PATH_STYLE` | `false` | `true` puts the bucket in the path (`endpoint/bucket/key`) instead of the host's name |
| `S3_PREFIX` | empty | Folders before every file, ending in `/`, such as `production/` |

## Watching

All optional. [MONITORING.md](MONITORING.md) says what each gives.

| Variable | Default | Meaning |
|---|---|---|
| `APP_VERSION` | empty | The version running, shown in metrics, error reports and traces |
| `METRICS_ADDR` | empty (no metrics); `:9090` in the Compose files | Where `/metrics` is answered. No sign-in: never publish it |
| `ERROR_REPORTING_DSN` | empty | `https://KEY@host/PROJECT` of a Sentry-compatible service; `https` in production. A secret |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | An OpenTelemetry collector over HTTP, such as `http://collector:4318` |
| `TRACE_SAMPLE_RATIO` | `0.1`; `1` in development Compose | Share of requests and jobs traced, 0 to 1 |

## CAPTCHA

The server, and the web server for its security policy. Off unless both keys are set
([AUTHENTICATION.md](AUTHENTICATION.md#captcha)).

| Variable | Default | Meaning |
|---|---|---|
| `TURNSTILE_SITE_KEY` | empty | The widget's public key. The Compose files also give the web server the address to allow (`CAPTCHA_SOURCE`) |
| `TURNSTILE_SECRET_KEY` | empty | A secret. Production refuses Cloudflare's published test keys |
| `TURNSTILE_VERIFY_URL` | Cloudflare | Only for tests against a stand-in. Refused in production |

## Online payments

The server and the worker. Off until the first three are set; they go together ([BILLING.md](BILLING.md#setting-it-up)).

| Variable | Default | Meaning |
|---|---|---|
| `RAZORPAY_KEY_ID`, `RAZORPAY_KEY_SECRET` | empty | The account's API keys. Secrets. Test keys outside production |
| `RAZORPAY_WEBHOOK_SECRET` | empty | Signs Razorpay's callbacks; you choose it when adding the webhook. A secret |
| `RAZORPAY_RECURRING` | `false` | `true` offers [automatic payment](BILLING.md#automatic-payment). Set it only once Razorpay has enabled recurring payments on the account |
| `RAZORPAY_API_URL` | `https://api.razorpay.com` | Only for tests against a stand-in. Production refuses any other |

## Browser notifications

Off until the first two are set, on the server and the worker alike ([SUPPORT.md](SUPPORT.md#browser-notifications)).

| Variable | Default | Meaning |
|---|---|---|
| `WEB_PUSH_PRIVATE_KEY` | empty | A key made by `server push-key`. A secret. A new one means every browser is turned on again |
| `WEB_PUSH_SUBJECT` | empty | Required with the key: `mailto:you@example.com` or an `https` address, shown to push services |
| `WEB_PUSH_ALLOW_PRIVATE` | `false` | Lets push addresses be plain `http` or on a private network, for a stand-in while developing. Refused in production |

## Email

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `SMTP_HOST` | yes | | Mail server |
| `SMTP_PORT` | | `587` | |
| `SMTP_TLS` | | `starttls` | `starttls`, `tls`, or `none` outside production. It never falls back to unencrypted |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | | | Signing in to the mail server |
| `MAIL_FROM` | yes | | Sender, such as `Starter Kit <no-reply@example.com>` |

## Text messages

| Variable | Default | Meaning |
|---|---|---|
| `SMS_PROVIDER` | empty | Empty (mobile sign-in off), `twilio`, `webhook`, or `mailpit` outside production |
| `SMS_DEFAULT_COUNTRY` | `US` | Chosen at first on the screen |
| `SMS_ALLOWED_COUNTRIES` | all | Comma-separated codes, such as `IN,US`. Limit it: sending codes costs money and attracts abuse |
| `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`, `TWILIO_FROM` | | For `twilio`. `TWILIO_FROM` is a number or a messaging service id |
| `SMS_WEBHOOK_URL`, `SMS_WEBHOOK_TOKEN` | | For `webhook`. `https` in production |

## Social sign-in

A provider is offered once all its variables are set; setting only some is an error. See
[AUTHENTICATION.md](AUTHENTICATION.md#setting-up-a-provider).

| Variable | Default |
|---|---|
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | |
| `MICROSOFT_CLIENT_ID`, `MICROSOFT_CLIENT_SECRET` | |
| `MICROSOFT_TENANT` | `common`; or `organizations`, `consumers`, a tenant id |
| `APPLE_CLIENT_ID`, `APPLE_TEAM_ID`, `APPLE_KEY_ID`, `APPLE_PRIVATE_KEY` | |

## Docker Compose (production)

Read from `.env.production`, which `scripts/init-production-env.sh` creates from `.env.production.example`; see
[DEPLOYMENT.md](DEPLOYMENT.md). Besides the server's variables above:

| Variable | Default | Meaning |
|---|---|---|
| `APP_DOMAIN` | | Required. The domain Caddy serves and gets a certificate for |
| `POSTGRES_PASSWORD` | random | Required. The database's owner, used by `migrate` and backups |
| `APP_DB_PASSWORD`, `APP_DB_USER` | random, `starterkit_app` | The account `api` and `worker` run as |
| `REDIS_PASSWORD` | random | Required |
| `POSTGRES_USER`, `POSTGRES_DB` | `app` | Database owner and name |
| `EXTRA_TRUSTED_PROXY` | none | The address range of a proxy of your own in front |
| `HTTP_PORT`, `HTTPS_PORT` | 80, 443 | Published ports |
| `APP_VERSION` | `local` | The tag of the built images, and the version reported |
| `DOCKER_SUBNET`, `DOCKER_IP_RANGE`, `WEB_ADDRESS`, `PROXY_ADDRESS` | `172.30.58.0/24`, `…128/25`, `…10`, `…11` | The containers' network. The two proxies' addresses are trusted |
| `COMPOSE_PROJECT_NAME` | `starter-kit-production` | Keeps several installations on one machine apart |

`APP_ENV`, `DATABASE_URL`, `REDIS_URL` and `TRUSTED_PROXIES` are set by the Compose file.

## Docker Compose (development)

Read from `.env`; `scripts/init-env.sh` creates it. Compose builds `DATABASE_URL` and `REDIS_URL` from these.

| Variable | Default | Meaning |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_DB` | `app` | Database user and name |
| `POSTGRES_PASSWORD`, `REDIS_PASSWORD` | random | Required. Used inside addresses, so use letters and digits |
| `AUTH_SECRET`, `ENCRYPTION_KEY` | random | Required |
| Mail and SMS variables | Mailpit, `SMS_DEFAULT_COUNTRY=IN` | Override to send for real; `SMS_PROVIDER=` switches mobile sign-in off |
| `MAILPIT_PORT`, `SMTP_HOST_PORT` | 8025, 1025 | Mailpit's screen and mail ports on this machine |
| `WEB_PORT`, `API_PORT`, `POSTGRES_PORT`, `REDIS_PORT`, `DOCS_PORT` | 5180, 8090, 5433, 6380, 8091 | Published on `127.0.0.1` only |
| `METRICS_PORT` | 9190 | The server's metrics, on `127.0.0.1` only |
| `DOCKER_SUBNET`, `DOCKER_IP_RANGE`, `DOCKER_WEB_ADDRESS` | `172.30.57.0/24`, `…128/25`, `…10` | The containers' network. The web server's address is the one trusted proxy |

The database passwords are set when the volumes are first made. After changing them, run `make reset`.

## Web application

| Variable | Used by | Default | Meaning |
|---|---|---|---|
| `API_PROXY` | development server | `http://localhost:8090` | Where `/api` is passed |
| `API_UPSTREAM` | web container | `http://api:8080` | Where `/api` is passed |
| `E2E_BASE_URL` | browser tests | `http://localhost:5180` | Application to test; `make e2e` sets it to its temporary stack |
| `E2E_MAILPIT_URL` | browser tests | `http://localhost:8025` | Where the tests read messages |
| `E2E_METRICS_URL` | browser tests | `http://localhost:9190/metrics` | Where the tests read metrics |

The built application has no settings of its own: it calls `/api/v1` on its own address.
