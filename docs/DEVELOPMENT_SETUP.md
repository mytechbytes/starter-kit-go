# Development setup

## Needed

| For | Tool |
|---|---|
| Everything in containers | Docker with Compose, `make`, `openssl` |
| Running the code on your machine | also Go 1.27 (an older 1.27 fetches the release `go.mod` names) and Node 24 |
| Browser tests | also Google Chrome |

## Everything in containers

The Go server's `docker compose` and `scripts/` commands, here and in the other documents, are run in `backend-go/`.
Its settings, `.env`, are there too. `make` tasks can also be run from the top folder, which passes them on:
`make up` there is `make up` in `backend-go/`. `make BACKEND=<name> ...` would pick another server's folder,
`backend-<name>/`.

```bash
make up      # builds, migrates, seeds, waits until healthy
make logs
make down    # stops; data is kept
make reset   # stops and deletes the local database and cache
```

## Code on your machine

Databases in containers, server and screens reloading from your files. The ports are the same as the containers', so
stop the containers' copies first if they run (`docker compose stop api worker web`).

```bash
make deps      # PostgreSQL, Redis and Mailpit
make migrate
make seed
make api       # in one terminal: http://localhost:8090
make worker    # in another: sends the messages
make web       # in a third: http://localhost:5180
```

Open the application on port 5180. The server accepts changes only from `APP_ORIGIN`, and the development server passes
`/api` to it.

If a port is taken, change it in `.env` (change `APP_ORIGIN` with `WEB_PORT`; `make web` always uses 5180). If the
Docker network range clashes with yours, set `DOCKER_SUBNET`, `DOCKER_IP_RANGE` and `DOCKER_WEB_ADDRESS`.

## Messages

By default everything sent in development appears in Mailpit at http://localhost:8025, text messages included
(addressed to `<number>@sms.test`). Links and codes are read there.

To use another mail server, such as a Mailtrap sandbox, set `SMTP_HOST`, `SMTP_PORT`, `SMTP_TLS=starttls`,
`SMTP_USERNAME` and `SMTP_PASSWORD` in `.env` and run `make up` again. Messages then go there instead of Mailpit, and
so do development text messages. `.env` is not committed; never put credentials in `.env.example`. A sandbox that
limits how fast it accepts mail only delays messages: the worker tries again.

## Social sign-in

Buttons appear once a provider's credentials are in `.env`: see
[AUTHENTICATION.md](AUTHENTICATION.md#setting-up-a-provider).

## Tests

```bash
make check     # formatting, go vet, generated code, TypeScript
make test      # Go tests (start their own containers) and screen tests
make coverage  # the same, saying how much of the code they run
make e2e       # browser tests, on a temporary stack of their own
make e2e-two   # the same against two servers that keep files in object storage
```

`make coverage` writes `backend-go/coverage.html` and `frontend/coverage/index.html`. On 29 November 2026 the tests ran
83.7% of the server's statements (generated query code included) and 94% of the screens' (the library's components left
out).

Browser tests include a phone-sized screen, which fails if any page it visits scrolls sideways.

On GitHub, for pull requests and pushes to `main` and `develop`, `.github/workflows/go.yml` runs the server's checks,
tests, vulnerability scan and browser tests, and `web.yml` the screens'. Browser tests run on three stacks: `make e2e`, `make e2e-two` and
`make e2e-captcha`. **It does not look for data races**: that happens on your machine, before committing.

The browser tests include an accessibility check of every page ([ACCESSIBILITY.md](ACCESSIBILITY.md)): a new page belongs in
its lists.

`make e2e` starts a second copy of the application on other ports, with Mailpit and no real services whatever `.env`
says, and removes it afterwards. It needs ports 5190, 8190, 5533, 6480, 8125 and 1125. The billing, administration, wording and phone tests sign in as
the sample super administrator with `SEED_PASSWORD`, which `make e2e` takes from `.env`; run any other way without
that variable, they are skipped.

### Data races

```bash
make hooks     # once in each copy of the repository
```

From then on, a commit that changes the server runs its tests with the race detector first, and is refused if they fail.
It takes about two minutes, less when little changed, as Go does not run unchanged packages again. It needs Go and
Docker running. `git commit --no-verify` skips it once; `make race` runs the same by hand.

The hook is a safeguard on your own machine, not a rule: Git does not turn it on by itself for someone who clones the
repository, and CI would not notice a race committed without it. Run `make race` before a release.

`make race` builds with the `fasthash` tag, which **hashes passwords weakly**. At full strength the same run takes some
twenty minutes. A program built with the tag refuses to start outside tests, and `make test` and CI test the real
strength.


`go test -short ./...` skips what needs containers.

To look for dependencies with known weaknesses:

```bash
cd backend-go && go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

```bash
cd frontend && npm audit
```

Screen tests use a stand-in server in `frontend/src/test/fake-api`; it is never part of the application.

## Common changes

**A database change.** Add `NNNNNN_name.up.sql` and `.down.sql` with the next number: in `backend-go/migrations/` for
the core, or in `backend-go/internal/modules/<name>/migrations/` for a [module](MODULES.md), numbered within
that folder. Core tables never refer to a module's. Never edit a released migration. The tests apply all of them to an
empty database, undo them one at a time and apply them again. Then record what changed, and read the difference before
committing it: `RECORD_DATABASE=1 go test ./internal/app -run TestTheDatabaseIsAsRecorded`.

Server tests run the application as the limited database account it has in production, so a change that needs more (to
delete invoices, say, or alter a table while running) fails there. Rights are granted in
`internal/platform/database/grant.go`; a table whose rows must never be deleted says so in its migration
(`COMMENT ON TABLE <name> IS 'kept: …';`).

**A query.** Write it in the module's `postgres/queries.sql`, then `make sqlc`. Commit the generated code.

**An address.** Add the handler in its module, the route in `internal/app/router.go` behind the right guard
([AUTHORIZATION_RBAC.md](AUTHORIZATION_RBAC.md)), and the path in `backend-go/api/openapi.yaml`. A test fails if routes and
document differ.

**A permission.** See [AUTHORIZATION_RBAC.md](AUTHORIZATION_RBAC.md#adding-a-permission).

**A module.** Create `internal/modules/<name>` with its domain, service, repository interface and `postgres/`
package; add it to `sqlc.yaml` and connect it in `internal/app/modules.go`. A module writes only its own tables and
declares interfaces for what it needs from others.

**A text.** Screens and server messages need their Hindi: see
[LANGUAGES_AND_THEMES.md](LANGUAGES_AND_THEMES.md#adding-text-as-a-developer).

**A feature behind a flag.** See [FEATURE_FLAGS.md](FEATURE_FLAGS.md#for-developers).

**Watching your changes.** The server's metrics are at http://localhost:9190/metrics. A worker job added in
`cmd/server/main.go` goes through `job(...)`, which counts and traces it. See [MONITORING.md](MONITORING.md).

**A screen.** Add it to `frontend/src/app/router/routes.tsx` and, for the menu, `frontend/src/app.config.ts`. Ask for
data only through `src/api`; build from `components/app` and `components/dashboard`. `src/test/rules.test.ts` checks
these rules.
