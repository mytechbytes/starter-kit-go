# Support and communication

Looking after people while the application runs: stopping changes for maintenance, telling them news, seeing what one of
them sees, bringing back a deleted team, and notifications in their browser.

| What | Permission | Held by default by |
|---|---|---|
| Switch maintenance mode | `platform:maintenance.mode.update` | Super Administrator, Administrator |
| Keep making changes during it | `platform:maintenance.mode.bypass` | Super Administrator, Administrator |
| Look at announcements | `platform:announcements.announcement.read` | Super Administrator, Administrator |
| Write them | `platform:announcements.announcement.update` | Super Administrator, Administrator |
| View the application as someone | `platform:users.user.impersonate` | **Super Administrator only** |
| Bring back a deleted team | `platform:teams.team.restore` (listing: `platform:teams.team.read`) | Super Administrator, Administrator |
| Browser notifications | Each person's own (`own:notifications.…`) | Everyone |

Everything an administrator does here is in the audit log. The server enforces every rule; screens only offer less.

## Maintenance mode

Administration → Maintenance (`/admin/maintenance`).

| While it is on | |
|---|---|
| Looking | Works as usual |
| Changing anything | Refused, `503` with the code `maintenance`, for everyone without the bypass permission |
| Signing in and out, second step, renewing a sign-in | Works |
| Registering, asking for or following a password reset, accepting invitations | Refused |
| Reporting a browser fault; the switch itself | Works |
| Scheduled work in the worker: billing, sending messages, clearing old records | **Goes on** |

- Everyone sees a notice, on the sign-in screens too, in their language if you wrote one, else your English, else the
  application's own words. An expected end can be shown; **nothing switches itself off**.
- It takes effect at once on every server instance (within 15 seconds if Redis could not carry the news), and on screens
  already open within a minute.
- Switching needs only `maintenance.mode.update`, so whoever may switch it off is never shut out of doing so. Give such a
  person `bypass` as well, or they cannot change anything else meanwhile.
- The refusals count as failed requests in the metrics, so the `ManyFailedRequests` alert can fire. Expect it, or
  silence it for the time.
- It stops changes made through the application. It does not stop an update or a migration from needing the server to
  restart ([DEPLOYMENT.md](DEPLOYMENT.md#updating)).

## Announcements

Administration → Announcements (`/admin/announcements`). A message shown at the top of every page to everyone signed in,
or to those with **one platform role**.

- A title (120 characters) and text (1,000), plain; English is required, other offered languages are optional. A reader
  without theirs sees the English.
- Information or Warning. From a time (at once if left empty) until a time (until removed if left empty).
- Each reader can put one away, which is remembered with their account. At most 5 show at once, the newest first.
- Changing one does not show it again to those who put it away.
- Open screens ask again every five minutes.
- Deleting a role deletes the announcements made to it.
- Nothing is emailed, and nobody signed out sees them.

## Viewing the application as someone

On a person's page, Registration tab → View as user. It is for finding out what they see; **nothing can be changed**.

| Rule | |
|---|---|
| Who | `users.user.impersonate`, and showing again who you are (password, or a recent sign-in for an account without one) |
| Whom | An active account that can do nothing you cannot, that is not yours, and that **cannot itself view others** |
| Why | A reason of 5 to 300 characters, which the person reads |
| How long | 30 minutes at most. Ends sooner when you stop, sign out, or sign in; when your own sign-in ends; and as soon as you lose the permission or the rank, or the account stops being active |
| What | Every page and list the person may open. Changing anything is refused (`403 view_only`), except which team is looked at, which stays the view's own. Downloading their data and exporting the audit log are refused |
| Told | The person, in the application and by email; it cannot be switched off |
| Recorded | `support.started` with the reason, and `support.ended` when it is stopped or signed out of. A view that runs out leaves no second entry: it ends 30 minutes after the first at the latest |

While it runs a banner stays on screen with the way back. **The view applies to the whole browser**: other tabs show it
too until it ends. It does not make the person look active, and does not appear among their sign-ins.

**What the viewer sees is the person's private information**, including team content, invoices, sign-in history and
network addresses. Give the permission to few, and say in your privacy text that support staff may look.

How it works: a session of the person's account that names the viewer, held in a cookie beside the viewer's own. Each
request checks the session, the viewer's sign-in, permission and rank. Once it no longer holds, the next request is
answered `401 support_ended` and is **not** carried out as the viewer; the screen reloads.

## Deleted teams

Administration → Teams → Deleted teams (`/admin/teams/deleted`).

| Comes back | Stays gone |
|---|---|
| The team, its settings and own roles | Its plan: put it on one again. Invoices and payments were never removed |
| Members and their roles. Someone whose role was deleted meanwhile gets the usual role for new members | Its logo, and the invitations that were open |

- If another team has taken its address meanwhile, it gets a new one.
- A team whose **owner's account is deleted** waits for the account: restore that first (Users → Deleted accounts). If
  the account was erased, the team cannot be restored.
- A person's own team is not listed: a restored account is given a new one.
- The owner is told.

## Browser notifications

A person turns them on under Settings → Notifications, on each device. What reaches the in-app list can then also be
shown by the browser, also while the application is closed, and is chosen per category like email.

### Setting it up

Off until the server and the worker have a key. Make one once, in `backend-go/`, and keep it:

```bash
docker compose run --rm --no-deps api push-key
```

Set `WEB_PUSH_PRIVATE_KEY` to it and `WEB_PUSH_SUBJECT` to `mailto:you@example.com`
([ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md#browser-notifications)). The worker needs a way out to the push
services of the browsers (Google, Mozilla, Apple, Microsoft). Browsers allow this over `https`, or on `localhost`.
**With a new key every browser must be turned on again.**

### Behaviour

| | |
|---|---|
| Where it goes | The browser's own push service, encrypted so that only that browser can read it (RFC 8291). The service learns that a message was sent, and when |
| What it shows | The notification's title and up to 500 characters, **which may appear on a locked screen** |
| Sign-ins | A browser belongs to the sign-in that turned it on. Signing out stops it; so does ending that sign-in from elsewhere, suspension, and its running out. Signing in again on it resumes |
| A shared computer | A browser someone else left on is switched off when the next person opens the application, not taken over |
| Choices | On by default once a device is added. Security alerts can be switched off for the browser; the application and email still get them |
| Limits | 10 devices a person; the oldest gives way. A message waits 24 hours at the push service |
| Failures | Retried like email. A browser the service no longer knows is forgotten |
| Support view | Cannot turn notifications on or off |

The address a browser registers is chosen by whoever registers it, and the server posts to it: only `https` is
accepted, redirects are not followed, and an address that leads into a private network is refused when connecting.
Addresses and keys are stored encrypted.

There is no mobile push: that needs a mobile application.

## Where it is

| What | Where |
|---|---|
| Maintenance, announcements | `backend-go/internal/modules/maintenance`, `announcements` |
| Support view | `security/support.go`, `admin/viewing.go`, `auth/authenticate.go` (`ViewOnly`) |
| Deleted teams | `teams/deleted.go` |
| Push | `platform/push`, `notifications/devices.go`, `frontend/public/sw.js`, `frontend/src/lib/push.ts` |
| Screens | `frontend/src/features/admin`, `components/app/banners.tsx`, `features/users/support-view.tsx`, `features/notifications/push.tsx` |
| Tables | Migration 17: `maintenance`, `announcements`, `announcement_dismissals`, `push_subscriptions`, two columns of `user_sessions` |
| Tests | `internal/app/{module_maintenance,module_announcements,support_view,deleted_teams,push}_test.go`, `platform/push`, `frontend/src/test/support.test.tsx`, `frontend/e2e/support.spec.ts` |

## Not tried, and not here

- **No real push service has received a message.** The encryption matches the standard's worked example, sending is
  tested against a stand-in, and in a real browser the service worker shows a delivered message. Try it with your key in
  Chrome, Firefox and Safari before relying on it.
- Viewing with the right to change things.
- Announcements to a team, by email, or to people signed out.
- Scheduling maintenance mode.
- Erasing a deleted team for good.
