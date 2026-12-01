# Monitoring

Knowing that something is wrong, and where: a crash screen, error tracking, metrics, traces and alerts.

| What | On by default | Turned on by |
|---|---|---|
| Logs (JSON, on standard output) | Yes | – |
| Health: `/healthz`, `/readyz` (database, cache, file storage), the dashboard | Yes | – |
| Crash screen in the web application | Yes | – |
| Metrics for Prometheus | Yes in the Compose files | `METRICS_ADDR` |
| Error tracking | No | `ERROR_REPORTING_DSN` |
| Traces (OpenTelemetry) | No | `OTEL_EXPORTER_OTLP_ENDPOINT` |

Variables: [ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md).

## When a screen fails

A screen that cannot be drawn shows a message with **Reload** and a way to the start, instead of a blank page. Inside the
application only the page is replaced: the menu stays. A page file that cannot be fetched, usually because the
application was updated, says so and offers to reload.

## Error tracking

Set `ERROR_REPORTING_DSN` to the DSN of a project in [Sentry](https://sentry.io) or a service that speaks its protocol,
such as GlitchTip, which you can run yourself. Give the server and the worker the same one.

| Reported | Source tag |
|---|---|
| Whatever the server or worker logs at the level of an error, panics included | `server`, `worker` |
| Faults in people's browsers: failed screens, and errors nothing else catches | `browser` |

A report holds the kind of fault, its message, a stack, the pattern of the address or the path of the page, a request
id (find it in the log), the environment and `APP_VERSION`.

**What is left out.** No account, name or caller's address is attached. Before anything leaves, text that looks like an
email address, a phone number in international form, a password in a connection address, a token, a key or what follows
`?` or `#` in an address is replaced. **This is pattern matching: it cannot recognise a person's name, or personal data
in a shape it does not expect.** Treat the error service as holding personal data, and say so in your privacy text.

- A browser sends its faults to this application (`POST /api/v1/errors`), never to the service: no other site is
  contacted, and the DSN stays on the server. At most 5 from one page load, 20 in ten minutes from one caller, 300 a
  minute in all. Anyone can call the address, so treat browser reports as unproven.
- The server sends at most 60 reports a minute from each process, and drops the rest (counted). A service that is down
  slows nothing; a warning is logged.
- Browser stacks point into built files. Uploading source maps to the service is not set up.

## Metrics

Each process answers `GET /metrics` on `METRICS_ADDR`, a port of its own. **It has no sign-in: never publish it.**
In development the server's is at http://localhost:9190/metrics. In production neither is published; run Prometheus on
the installation's `default` network (the command is run in `backend-go/`), with [prometheus.example.yml](../backend-go/deploy/prometheus/prometheus.example.yml) and
[alerts.yml](../backend-go/deploy/prometheus/alerts.yml):

```bash
docker run -d --name prometheus --network starter-kit-production_default -p 127.0.0.1:9191:9090 -v "$PWD/deploy/prometheus/prometheus.example.yml:/etc/prometheus/prometheus.yml:ro" -v "$PWD/deploy/prometheus/alerts.yml:/etc/prometheus/alerts.yml:ro" prom/prometheus
```

Sending alerts to people needs Alertmanager or your monitoring service; neither is set up.

All names begin `starterkit_`. Go and process figures (`go_*`, `process_*`) come too.

| Figure | Labels | From |
|---|---|---|
| `http_requests_total` | `method`, `route`, `status` | Server |
| `http_request_duration_seconds` | `method`, `route`; live connections left out | Server |
| `http_requests_in_flight` | | Server |
| `faults_total` | `source`: server, worker, browser | Both |
| `fault_reports_total` | `outcome`: sent, failed, dropped | Both |
| `messages_total` | `channel` (email, sms, push, webhook), `result`: sent, retry, failed, skipped | Worker |
| `job_runs_total`, `job_duration_seconds`, `job_last_success_timestamp_seconds` | `task`: delivery, sweep, role_news, billing, prune, webhooks, payments; `result` | Worker |
| `database_connections` | `state`: in_use, idle, limit | Both |
| `messages_waiting`, `messages_given_up_last_day` | | Server |
| `worker_alive` | | Server |
| `build_info` | `release` | Both |

A figure that cannot be read, such as `worker_alive` while Redis is away, is left out rather than reported as zero.
No label holds anything a person typed: addresses are grouped by pattern.

## Traces

Set `OTEL_EXPORTER_OTLP_ENDPOINT` to an OpenTelemetry collector over HTTP (for example `http://collector:4318`; traces
go to `/v1/traces` under it). `TRACE_SAMPLE_RATIO` is the share traced: 0.1 by default, 1 in development Compose.
Other `OTEL_EXPORTER_OTLP_*` variables, such as headers, are read by the OpenTelemetry library; pass them to the
containers yourself.

| Span | Under |
|---|---|
| `GET /api/v1/teams/{teamId}` (each request, but health checks and live connections) | |
| `job billing`, `job sweep`, … | |
| `db GetTeam` (each query, by name) | The request or job that ran it |

Queries' values, database error messages and addresses as typed are not recorded. A trace id sent by a caller is not
taken up. Traced requests carry `trace_id` in the log. Calls to mail, SMS and identity providers have no spans of
their own.

## Alerts

The example rules and what to do. Set the thresholds to your own traffic.

| Alert | Means | Do |
|---|---|---|
| ServerDown | Prometheus cannot reach the server | `docker compose ps`; the api's logs; [DEPLOYMENT.md](DEPLOYMENT.md#watching-it) |
| WorkerDown | No worker heard from for 5 minutes | Is the worker running? Its logs. Redis |
| ManyFailedRequests | Over 5% of requests fail | Is maintenance mode on? Its refusals count. Otherwise faults in the log or error service; `/readyz` for what is unreachable; roll back a recent update |
| SlowRequests | 95th percentile over a second | Which `route`; database load and connections; traces of slow requests |
| ServerFaults | Faults logged by the server or worker | The error service or the log, by `request_id` |
| BrowserFaults | Many faults from browsers | Was an update just made? The reports' pages and messages. Remember anyone can send them |
| FaultReportsFailing | The error service refuses or cannot be reached | The warning "fault not reported" in the log; the DSN; the service |
| MessagesWaiting | Due for over five minutes | The worker; the mail or SMS service; Administration → Sent messages |
| MessagesGivenUp | Given up after every retry | Administration → Sent messages says why. They are not sent again |
| JobFailing | A worker job fails repeatedly | The worker's log for that job |
| BillingNotRun | No successful billing run for an hour | The worker's log. Nothing is lost: what is due is billed when it runs |
| DatabaseConnectionsExhausted | Over 90% of the pool in use | Slow queries (traces); more instances need a larger database limit; `pool_max_conns` in `DATABASE_URL` |

## Where it is

| What | Where |
|---|---|
| Error reporting and scrubbing | `backend-go/internal/platform/report` |
| Metrics, traces | `backend-go/internal/platform/metrics`, `tracing` |
| Wiring | `backend-go/cmd/server/observe.go`, `backend-go/internal/app/{telemetry,browser_faults}.go` |
| Crash screen, browser reports | `frontend/src/components/app/crash.tsx`, `frontend/src/lib/faults.ts` |
| Tests | the packages above, `internal/app/monitoring_test.go`, `cmd/server/commands_test.go`, `frontend/src/test/crash.test.tsx`, `frontend/e2e/monitoring.spec.ts` |

## Checked, and not

Checked against stand-ins: reports reach a service speaking the protocol, spans reach a collector, and the alert rules
name only figures that exist. **Not tried:** a real Sentry or GlitchTip, a real collector, a running Prometheus, and
`promtool check rules`.
