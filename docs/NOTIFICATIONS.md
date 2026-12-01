# Notifications

How people are told about things: inside the application, by email, by text message and in their browser.

## How a message travels

```mermaid
flowchart LR
  S[A service raises an event] -->|same transaction as the change| N[(notification)]
  S --> D[(one delivery per other channel, encrypted)]
  N -->|after commit| R[(Redis publish)]
  R --> H[each server's hub] -->|Server-Sent Events| B[open screens]
  D -->|after commit| Q[queue] --> W[worker] --> P[SMTP, SMS gateway or browser push service]
```

- If the change is undone, nobody is told of it.
- If the queue cannot be reached, a sweep every 15 seconds sends what is waiting.
- A failed send is tried again after 30 seconds, 2, 10 and 30 minutes, then given up. A message whose link or code has
  expired is not sent. The content is erased once sent or given up.

## Two ways to send

| | `Notifier.Notify` | `Notifier.Send` |
|---|---|---|
| For | news about an account | what joining and recovery cannot do without |
| To | a user | an address or number, with or without an account |
| Channels | those the event uses and the person left on | the one named |
| Examples | team changes, security alerts, welcome | confirm an address, reset a password, a code, an invitation |

## Events

Each event is defined once, in `backend-go/internal/modules/notifications/catalogue.go`: its category, built-in wording
for each channel, the placeholders it has and those it cannot do without.

| Category | Events | Channels |
|---|---|---|
| Account (nobody chooses) | welcome; confirm account or address; reset password; account exists; mobile code; team invitation by email; invitation to the application; the link that moves a recovered account | in-app (welcome), email, SMS (code) |
| Security | an administrator viewed the account; password, email, mobile number, passkey and provider changes; two-step on and off; sign-in from a new device; a session ended because its key was used twice; account suspended, deactivated or activated, platform role changed, two-step verification turned off and recovery started, by an administrator; what a platform role may do changed | in-app, email (only in-app for the last); SMS for password changed, two-step off by oneself and new device |
| Teams | invitation received; invitation accepted; added; removed; suspended; reactivated; role changed; a role's permissions changed; ownership received | in-app, email (not for invitation received or permissions changed); SMS for added |
| Billing | plan started; plan ended; trial started and ending; invoice issued, overdue and cancelled; credit note; payment received, failed, refunded and cancelled; automatic payment on, ended, failed and above its limit. To those who may see the team's invoices | in-app, email |
| Administration | an administrator archived, restored, deleted or handed on a team (to its owner) | in-app, email |

Nobody is told about what they did to a team themself, or about a role they edited. Administrators' changes to an
account are security alerts, and an added person's invitation is an account message. Editing what a shared role or a
team's own role may do tells its holders; the worker tells a shared role's holders a page at a time
(`role_announcements`).

**New device** means a browser and operating system, as the browser describes itself, with which the account has not
signed in successfully among its last 200 sign-ins. The first sign-in is never reported. It helps people notice; it is
not a security control, as the description can be imitated.

## Choices

A person chooses per category and channel. Defaults: in-app and email on, text messages off, browser on once a device
is added.

- Security alerts cannot be turned off in the application or by email, so that someone who gets into an account cannot
  silence the warnings.
- Text messages need a mobile number on the account and a configured SMS provider.
- **Browser notifications** repeat what is shown inside the application, in the same words, on devices the person turned
  on. They need a key ([SUPPORT.md](SUPPORT.md#browser-notifications)) and have no templates of their own.

## The notification centre

| What | How |
|---|---|
| Inbox, unread, archived | `GET /notifications?status=`; also `category`, `q`, paging, `sort=createdAt` |
| Count for the bell | `GET /notifications/summary` |
| Read, unread, archive, restore, delete | `POST /notifications/{action}` with up to 100 `ids` |
| Mark all as read | `POST /notifications/read-all` |

Every query is limited to the caller; ids that belong to others are passed over. Archiving also marks as read.
Deleting empties the words and hides the row.

## Live updates

`GET /notifications/stream` is a Server-Sent Events connection that says only that something changed; the screen then
asks for what it shows. Nothing about a notification travels over the stream or Redis.

- A heartbeat every 20 seconds keeps it open and ends it if the sign-in has ended.
- It closes after five minutes and the browser reconnects, with a renewed sign-in if needed.
- At most 8 streams per person on each server. A hidden tab holds none. Screens also look once a minute.
- Several servers work: each listens to Redis for all of them.

**A proxy in front must not buffer this address** and must allow a response to stay idle for more than 20 seconds. The
answer carries `X-Accel-Buffering: no`, which nginx obeys. Behind HTTP/1.1 a browser allows six connections to one
address; serve production over HTTP/2.

## Rewording messages

Administration → Templates, or `/admin/notification-templates` (`platform:notifications.template.read` and `.update`).
An administrator's wording is stored over the built-in one and can be removed to return to it. Changes are audited.

- Only text and plain placeholders such as `{{.Name}}`. Conditions, loops, functions and definitions are refused.
- Only the event's own placeholders; required ones, such as a link or code, cannot be removed from email or SMS.
- If stored wording can no longer be filled, the built-in wording is sent and the fault logged, so that a bad template
  never stops a password change.
- **Each language is worded on its own**: choose it at the top of the page. A message goes in its recipient's language:
  the administrator's wording in it, else the built-in one (`catalogue_hi.go`), else the English the same way.

## Adding an event

1. Add a constant and a `Definition` in `catalogue.go`: category, name, variables with examples, wording.
2. Raise it inside the transaction of the change:

```go
err := notifier.Notify(ctx, notifications.Notice{
	Event: notifications.InvoiceIssued, UserID: userID, TeamID: &teamID,
	Path: "/teams/" + teamID.String() + "/billing", Data: map[string]string{"Number": number},
})
```

`App`, `Name`, `Reset` and `Link` (the application's address plus `Path`) are filled in. A new category with events
appears in people's preferences by itself; add its label to `Categories`.

Add the Hindi wording to `catalogue_hi.go`. Tests fail if built-in wording uses a placeholder its definition does not
list, or an event lacks Hindi.

A day or time is given to a message in a form for programs (`notifications.On`, `notifications.At`) under a name listed
in `notifications/dates.go`, and is spelled in the recipient's language when the message is written. Times are UTC.

## Adding a channel

Add a `Channel`, a sender interface in `platform`, its case in `Notifier.Notify` and `Dispatcher.send`, its length
limits in `templates.go`, and the value to the `channel` checks in a migration. Providers for existing channels
implement `mail.Sender` or `sms.Sender`.

## How long it is kept

The worker removes notifications after a year, deleted ones after 30 days, and the records of messages sent or given up
after 90 days ([DEPLOYMENT.md](DEPLOYMENT.md#old-records)).

## Not here

- Sending a failed message again. Administrators see what was sent under Sent messages
  ([ADMINISTRATION.md](ADMINISTRATION.md#sent-messages)).
- Names in a notification stay as they were when it was written, also after that person's account is deleted.
- No mobile push.
