# Common tasks of the Go server, run in this folder (or from elsewhere with `make -C backend-go ...`). `make help`
# lists them.
-include .env
export

# The React application, which this server serves.
WEB = ../frontend

LOCAL_DATABASE_URL = postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable
LOCAL_REDIS_URL    = redis://:$(REDIS_PASSWORD)@localhost:$(REDIS_PORT)/0
# Messages go to the Mailpit container unless .env names a real server.
LOCAL              = DATABASE_URL='$(LOCAL_DATABASE_URL)' REDIS_URL='$(LOCAL_REDIS_URL)' HTTP_ADDR=127.0.0.1:$(API_PORT) \
	SMTP_HOST='$(or $(SMTP_HOST),localhost)' SMTP_PORT='$(or $(SMTP_PORT),$(SMTP_HOST_PORT),1025)' SMTP_TLS='$(or $(SMTP_TLS),none)' \
	MAIL_FROM="$${MAIL_FROM:-Starter Kit <no-reply@example.com>}" SMS_PROVIDER="$${SMS_PROVIDER-mailpit}"
SQLC_IMAGE         = sqlc/sqlc:1.31.1
# Only what the generator reads and writes is shown to it: this folder also holds the settings, secrets included.
SQLC               = docker run --rm -v "$(CURDIR)/sqlc.yaml:/src/sqlc.yaml:ro" -v "$(CURDIR)/migrations:/src/migrations:ro" \
	-v "$(CURDIR)/internal:/src/internal" -w /src $(SQLC_IMAGE)
# The core's queries, and those of each module that brings its own settings.
SQLC_FILES         = sqlc.yaml $(wildcard internal/modules/*/sqlc.yaml)

.PHONY: help env up down reset logs deps migrate seed api worker web sqlc sqlc-check check test test-backend test-frontend race hooks coverage e2e e2e-two e2e-captcha

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

env: ## Make .env with random passwords
	./scripts/init-env.sh

up: env ## Build and start everything in containers
	docker compose up --build --detach --wait

down: ## Stop the containers, keeping the data
	docker compose down

reset: ## Stop the containers and DELETE the local database and cache
	docker compose down --volumes

logs: ## Follow the logs
	docker compose logs --follow

deps: env ## Start only PostgreSQL, Redis and Mailpit, to run the code on this machine
	docker compose up --detach --wait postgres redis mailpit

migrate: ## Bring the local database up to date
	$(LOCAL) go run ./cmd/server migrate up

seed: ## Add the sample accounts to the local database
	$(LOCAL) go run ./cmd/server seed

api: ## Run the server on this machine (needs deps and migrate)
	$(LOCAL) go run ./cmd/server serve

worker: ## Run the message worker on this machine
	$(LOCAL) go run ./cmd/server worker

web: ## Run the web application on this machine, reloading as you edit
	cd $(WEB) && API_PROXY=http://localhost:$(API_PORT) npm run dev

sqlc: ## Write Go code from the SQL queries
	@for file in $(SQLC_FILES); do echo "queries of $$file"; $(SQLC) generate -f $$file || exit 1; done

sqlc-check: ## Fail if the Go code for the SQL queries is not current
	@for file in $(SQLC_FILES); do echo "queries of $$file"; $(SQLC) diff -f $$file || exit 1; done

check: sqlc-check ## Formatting, vetting, types, and that generated code is current
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w" && exit 1)
	go vet ./...
	cd $(WEB) && npm run check

test: test-backend test-frontend ## Run all tests but the browser ones

test-backend: ## Server tests, with throwaway PostgreSQL and Redis containers
	go test ./...

test-frontend: ## Screen tests
	cd $(WEB) && npm test

# The "fasthash" tag hashes passwords weakly. At full strength, with the race detector watching, hashing is most of the
# time the server tests take: some twenty minutes instead of two. A program built with the tag refuses to run.
race: ## Server tests with the race detector (the pre-commit hook runs this)
	go test -race -tags fasthash -timeout 15m ./...

hooks: ## Look for data races before each commit that changes the server
	git config core.hooksPath .githooks
	@echo "On: scripts/pre-commit runs before commits. 'git commit --no-verify' skips it once."

coverage: ## Run those tests and report how much of the code they run (details in the files named)
	go test -coverprofile=coverage.out -coverpkg=./... ./... && go tool cover -html=coverage.out -o coverage.html
	@echo "Server, all packages:" && go tool cover -func=coverage.out | tail -n 1 && echo "Details: coverage.html"
	cd $(WEB) && npm run coverage
	@echo "Details: $(WEB)/coverage/index.html"

# A key made for one run of the browser tests, and thrown away with their stack.
E2E_PUSH_KEY := $(shell openssl rand -base64 32 2>/dev/null | tr '+/' '-_' | tr -d '=')

# The browser tests get a stack of their own, thrown away afterwards: their messages go to Mailpit whatever .env says,
# nothing reaches a real service, and the development database is not filled with test accounts.
E2E_STACK = APP_ENV=development APP_ORIGIN=http://localhost:5190 WEB_PORT=5190 API_PORT=8190 POSTGRES_PORT=5533 \
	REDIS_PORT=6480 MAILPIT_PORT=8125 METRICS_PORT=9290 ERROR_REPORTING_DSN= OTEL_EXPORTER_OTLP_ENDPOINT= SMTP_HOST_PORT=1125 DOCKER_SUBNET=172.31.57.0/24 DOCKER_IP_RANGE=172.31.57.128/25 \
	DOCKER_WEB_ADDRESS=172.31.57.10 SMTP_HOST=mailpit SMTP_PORT=1025 SMTP_TLS=none SMTP_USERNAME= SMTP_PASSWORD= \
	SMS_PROVIDER=mailpit SMS_DEFAULT_COUNTRY=IN SMS_ALLOWED_COUNTRIES= GOOGLE_CLIENT_ID= GOOGLE_CLIENT_SECRET= \
	MICROSOFT_CLIENT_ID= MICROSOFT_CLIENT_SECRET= APPLE_CLIENT_ID= APPLE_TEAM_ID= APPLE_KEY_ID= APPLE_PRIVATE_KEY= \
	WEB_PUSH_PRIVATE_KEY=$(E2E_PUSH_KEY) WEB_PUSH_SUBJECT=mailto:e2e@example.com STORAGE_DRIVER=local S3_BUCKET= \
	ENCRYPTION_OTHER_KEYS= WEBHOOKS_ALLOW_PRIVATE=true \
	RAZORPAY_KEY_ID=rzp_test_stand_in RAZORPAY_KEY_SECRET=stand-in-secret RAZORPAY_WEBHOOK_SECRET=stand-in-hook-secret \
	RAZORPAY_API_URL=http://host.docker.internal:5599 RAZORPAY_RECURRING=true TURNSTILE_SITE_KEY= TURNSTILE_SECRET_KEY= TURNSTILE_VERIFY_URL=
E2E_COMPOSE = $(E2E_STACK) docker compose --project-name starter-kit-e2e

e2e: env ## Browser tests, on a temporary stack of their own (needs Docker and Google Chrome)
	$(E2E_COMPOSE) down --volumes >/dev/null 2>&1; $(E2E_COMPOSE) up --build --detach --wait
	cd $(WEB) && E2E_BASE_URL=http://localhost:5190 E2E_MAILPIT_URL=http://localhost:8125 E2E_METRICS_URL=http://localhost:9290/metrics npm run e2e; \
		status=$$?; cd "$(CURDIR)" && $(E2E_COMPOSE) down --volumes; exit $$status

# With a CAPTCHA set up, checked by a stand-in on this machine. The widget is played by the test itself.
E2E_CAPTCHA_STACK = $(E2E_STACK) TURNSTILE_SITE_KEY=e2e-site-key TURNSTILE_SECRET_KEY=e2e-secret-key \
	TURNSTILE_VERIFY_URL=http://host.docker.internal:5598/verify
E2E_CAPTCHA_COMPOSE = $(E2E_CAPTCHA_STACK) docker compose --project-name starter-kit-e2e

e2e-captcha: env ## Browser tests of the check that a person is asking
	$(E2E_CAPTCHA_COMPOSE) down --volumes >/dev/null 2>&1; $(E2E_CAPTCHA_COMPOSE) up --build --detach --wait
	cd $(WEB) && E2E_BASE_URL=http://localhost:5190 E2E_MAILPIT_URL=http://localhost:8125 E2E_CAPTCHA=1 npm run e2e -- captcha.spec.ts; \
		status=$$?; cd "$(CURDIR)" && $(E2E_CAPTCHA_COMPOSE) down --volumes; exit $$status

# The same tests against two servers that keep files in object storage.
E2E_TWO = $(E2E_STACK) METRICS_PORT_LAST=9291 API_PORT_LAST=8191 docker compose --project-name starter-kit-e2e \
	--file docker-compose.yml --file deploy/compose.two-instances.yml

e2e-two: env ## Browser tests with two server instances and object storage
	$(E2E_TWO) down --volumes >/dev/null 2>&1; $(E2E_TWO) up --build --detach --wait
	cd $(WEB) && E2E_BASE_URL=http://localhost:5190 E2E_MAILPIT_URL=http://localhost:8125 \
		E2E_METRICS_URL=http://localhost:9290/metrics,http://localhost:9291/metrics npm run e2e; \
		status=$$?; cd "$(CURDIR)" && $(E2E_TWO) down --volumes; exit $$status
