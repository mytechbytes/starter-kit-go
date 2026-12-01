# Roadmap

What is missing or only partly done, as phases that follow the nine in [ARCHITECTURE.md](ARCHITECTURE.md#11-delivery-plan).
Written on 29 November 2026. **Phases 10 to 14 and 16 are built, and part of 15 (passkeys and CAPTCHA); the rest of 15
is not.** Phase 14's payments still wait to be proven against Razorpay.

Each phase is finished as the earlier ones were: server enforcement, screens in English and Hindi, light and dark and
phone sizes, migrations, API description, server, screen and browser tests, and documentation.

| Phase | Delivers | Size | Needs first |
|---|---|---|---|
| 10 Reliability and monitoring ✔ | Crash screen, error tracking, metrics, tracing | Small | – |
| 11 Production infrastructure ✔ | Object storage, key rotation, CI running | Medium | An S3-compatible bucket; a GitHub repository |
| 12 Support and communication ✔ | Maintenance mode, announcements, signing in as a user, deleted teams, browser push | Large | – |
| 13 Integrations ✔ | API keys, outgoing webhooks | Medium | – |
| 14 Payments and plans ✔ | Online payments, trials, discounts, proration, plan limits, targeted flags | Large | A payment provider and its test keys |
| 15 Stronger sign-in (partly) | Passkeys, bot protection, single sign-on, user provisioning | Large | A CAPTCHA provider; an identity provider to test with |
| 16 Polish ✔ | Search across records, onboarding, accessibility, Hindi invoices | Medium | – |

Size compares the phases with each other. It is not a time estimate.

**Order.** 10 and 11 come first: they make every later phase safer to run. 12 to 16 do not depend on each other, and plan
limits (14) can now cover API keys (13).

## Phase 10: Reliability and monitoring ✔

Done on 29 November 2026: [MONITORING.md](MONITORING.md).

| Item | Built | Not tried |
|---|---|---|
| Crash screen | Around the application and each page, also for a page file gone after an update | |
| Error tracking | Server, worker and browser faults to a Sentry-compatible service, off unless configured, scrubbed | A real Sentry or GlitchTip |
| Metrics | Requests, faults, messages, jobs, database, worker; on a port that is not published | A running Prometheus |
| Tracing | Requests, queries and jobs to an OpenTelemetry collector, off unless configured | A real collector |
| Alerts | Example rules, each with what to do | `promtool`; sending alerts to people |

A forced failure in the browser shows the crash screen and is counted (browser test); delivery to the error service is
proven against a stand-in (server tests).

## Phase 11: Production infrastructure ✔

Built on 29 November 2026: [DEPLOYMENT.md](DEPLOYMENT.md#object-storage).

| Item | Built | Not tried or not done |
|---|---|---|
| File storage | An S3-compatible adapter beside the folder, and `copy-files` to move existing files either way | A real storage service: tests use a stand-in |
| Encryption key | Further keys that open what is stored, and `reencrypt` to move it to the current one | |
| Continuous integration | The repository is on GitHub and the workflow runs there. The race detector runs before commits instead (`make hooks`) | Protecting `main`, which is a setting of the repository (and may need a paid GitHub plan) |
| Several server instances | Server tests and the browser tests against two, behind the web server, with object storage | Servers on more than one machine |

**Done when** files survive replacing the server, a key is rotated without signing anyone out of two-step verification,
and CI is green. All three are shown: the first two by tests, the third by the run on the pull request. The result of
its dependency scan is read by the repository's owner.

## Phase 12: Support and communication ✔

Done on 29 November 2026: [SUPPORT.md](SUPPORT.md).

| Item | Built | Not tried or left out |
|---|---|---|
| Maintenance mode | A switch with a notice in each language; changes refused except for those allowed, and signing in and out | Scheduling it |
| Announcements | To everyone or one platform role, between dates, in each language; each reader puts them away | To teams, or by email |
| Signing in as a user | Viewing only: Super Administrator by default, 30 minutes, proof and a reason, banner, person told, recorded | Changing things while viewing, by choice |
| Deleted teams | Listed and restored with members and roles | Erasing one for good |
| Browser push | A channel with the same choices, per device, off until a key is set | A real push service. Mobile push waits for a mobile application |

Each has its permission (push is each person's own), is covered by server, screen and browser tests, and what
administrators do appears in the audit log.

## Phase 13: Integrations ✔

Done on 29 November 2026: [INTEGRATIONS.md](INTEGRATIONS.md).

| Item | Built | Not tried or left out |
|---|---|---|
| API keys | Per team, chosen permissions up to managing members, shown once, hashed, expiring, revocable, a limit each | Keys for the platform or a person; limits by plan or network address |
| Webhooks | 23 events and a test message, signed, retried for about seven hours, history for 30 days, private addresses refused | A receiver across the internet; two secrets at once while changing one |
| Developer documentation | A guide with `curl`, Node.js and Python examples; its example signature is checked by a test | |

**Done when** a program with a key can do exactly what the key allows in its own team and nothing in another, and a
receiver can verify a webhook. Both are shown by server tests and a browser test.

## Phase 14: Payments and plans ✔

Built on 29 November 2026: [BILLING.md](BILLING.md).

| Item | Built | Not tried or left out |
|---|---|---|
| Online payments | Razorpay payment pages, signed callbacks, asking when news is lost, refunds, money that fits no invoice. A payment and a refund made with test keys | **Razorpay's own callbacks**; a live payment |
| Automatic charging | Saving a card, charging plan invoices up to a chosen most, retries, stopping; off by default | **Anything against Razorpay**: it needs recurring payments enabled on the account. UPI and bank mandates |
| Trials and coupons | One trial a team; percentage or amount coupons given by administrators | Teams entering codes |
| Changing plan | Settled at once with a credit note; credit used by later invoices | Credit written by hand or paid out |
| Tax | One rate, or India's GST with nothing charged abroad | An accountant's check; e-invoicing, reverse charge; rules of other countries |
| Plan limits | Members, API keys, webhooks, own roles, storage, API requests | Requests by people using the screens |
| Feature flags | Everyone, or by plan, team and share of teams | Aiming at particular people |

**Done when** a payment in the provider's test mode settles an invoice once, also when its callback arrives twice or late.
With Razorpay test keys, a payment settled its invoice once, learned of by asking. A callback arriving twice or late
is shown against a stand-in only. **The payment part is not proven until Razorpay's own callbacks are received**, which
needs a public address.

**Decided:** Razorpay; billing in India and abroad; India's GST; a plan change settles at once.

## Phase 15: Stronger sign-in (partly)

Passkeys and a CAPTCHA built on 29 November 2026: [AUTHENTICATION.md](AUTHENTICATION.md#passkeys).

| Item | Built | Not tried or not done |
|---|---|---|
| Passkeys | Adding, signing in, second step, removing; counted as a way in | A real phone, security key or password manager: tests use software devices, Chrome's included |
| Bot protection | Cloudflare Turnstile on joining and after repeated tries, off unless configured | Cloudflare itself: tests use a stand-in |
| Single sign-on | Google, Microsoft, Apple as before | SAML and OpenID Connect set up per team, with verified domains |
| Provisioning | | SCIM |

**Done when** each works against a local stand-in and once against a real provider, and none can take over an existing
account without proof. The stand-in and proof parts are shown by tests; **the real provider part is open.**

**Decided:** single sign-on and SCIM wait until a business customer asks.

## Phase 16: Polish ✔

Built on 29 November 2026.

| Item | Built | Not tried or left out |
|---|---|---|
| Search | People, teams and invoices beside pages, each only for those who could open it | Other records; matching beyond parts of names, numbers and addresses |
| Onboarding | A checklist for a person and for a team, hidden once done or put away | Showing a hidden one again |
| Accessibility | An audit against WCAG 2.1 AA, fixes, automated checks of every page ([ACCESSIBILITY.md](ACCESSIBILITY.md)) | Screen readers, real users, zoom and text spacing; chart colours remain below the contrast asked for |
| Invoices and dates | Hindi invoice PDFs and dates in messages | Hindi in a PDF cannot be searched or copied; subscription lines on invoices stay English; no review by a native speaker |

**Done when** the accessibility checks pass and no search result shows what its reader could not open. Both are shown:
the first by a browser test, the second by a server test that opens every result of every sample account.

## Alongside: checks only you can do

These need your accounts, money or judgement, and can happen at any time. Do them before real people rely on the kit.

- [ ] Try Google, Microsoft, Apple and the SMS service with real credentials, and mail through your own domain.
- [ ] Replace the terms and privacy texts.
- [ ] Have a native speaker review the Hindi.
- [ ] Deploy to a real server and domain, and restore a backup somewhere else.
- [ ] Give the server a public address and watch Razorpay's callbacks arrive; ask Razorpay to enable recurring
  payments and try automatic charging in test mode.
- [ ] Have an accountant check the GST, invoices and credit notes.
- [ ] Rerun the Go vulnerability scan ([SECURITY.md](SECURITY.md#dependencies)).
- [ ] Have someone independent test the security.

## Not planned

Organizations above teams (a separate starter kit), and a mobile application (the server can serve one its wording and
feature flags).
