# API keys and webhooks

Connecting other systems to a team: a **key** lets a program act in the team, and a **webhook** tells your system what
happens in it. Both belong to one team and reach nothing outside it.

Both are found on a team's pages (**API keys**, **Webhooks**) and can be switched off for everyone with the feature flag
`integrations` ([FEATURE_FLAGS.md](FEATURE_FLAGS.md)).

| Permission in the team | Allows | Held by default by |
|---|---|---|
| `team:integrations.key.read` | Seeing keys (never the key itself) | Team Owner, Team Admin |
| `team:integrations.key.update` | Creating and revoking keys | Team Owner, Team Admin |
| `team:integrations.webhook.read` | Seeing webhooks and what was sent. Addresses are cut after the host | Team Owner, Team Admin |
| `team:integrations.webhook.update` | Adding, changing and deleting webhooks | Team Owner, Team Admin |

A team can give these to, or take them from, other roles. Platform administrators have no way into a team's keys or
webhooks.

## API keys

### Make one

Team → API keys → Create API key. Choose a name, what it may do, when it stops working (up to 365 days) and how many
requests a minute it may make (120 unless you say otherwise, at most 1,000). You are asked for your password. **The key
is shown once**; only its hash is kept. A team has at most 20 working keys.

### Use it

Send it with every request. No cookie, `Origin` or `X-Requested-With` header is needed.

```bash
export APP=https://app.example.com
export TEAM=your-team-id
export KEY=sk_your_key

curl -H "Authorization: Bearer $KEY" "$APP/api/v1/teams/$TEAM/members?page=1&pageSize=20"
```

Invite someone (the role's id comes from `GET .../roles`):

```bash
curl -X POST "$APP/api/v1/teams/$TEAM/invitations" \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"email":"new@example.com","roleId":"ROLE_ID","expiresInDays":7}'
```

The team's id is in the address of its pages. Every parameter and answer is in the API description
([API_DOCUMENTATION.md](API_DOCUMENTATION.md)), where the addresses a key may call carry the `apiKey` scheme.

### What a key can call

Paths start with `/api/v1/teams/{teamId}`. **Every other address refuses a key**, whatever it holds.

| Request | Permission the key needs |
|---|---|
| `GET` the team | `team:teams.team.read` (every key has it) |
| `PATCH` the team | `team:teams.team.update` |
| `GET /members`, `GET /members/{memberId}`, `GET /invitations` | `team:members.member.read` |
| `POST /members` | `team:members.member.create` |
| `PATCH /members/{memberId}`, `POST .../suspend`, `POST .../reactivate` | `team:members.member.update` |
| `DELETE /members/{memberId}` | `team:members.member.remove` |
| `POST /invitations`, `POST .../resend`, `DELETE /invitations/{invitationId}` | `team:members.member.invite` |
| `GET /roles` | `team:authorization.role.read` |
| `GET /billing` | `team:billing.subscription.read` |
| `GET /billing/invoices`, `.../{invoiceId}`, `.../{invoiceId}/pdf` | `team:billing.invoice.read` |
| `GET /billing/payments` | `team:billing.payment.read` |

A key can never delete or archive a team, hand over ownership, edit roles, or make keys or webhooks.

### The rules

- A key does **no more than the person who made it can do now**. If they lose a permission, so does the key; if they
  leave the team or their account is suspended or deleted, it is refused. The list shows such a key as *Stopped*.
- The team's own rules still apply: for example, a key cannot change a member whose role can do more than the key.
- The audit log names who made the key, and records the key's id and name with each change it makes.
- Revoking is immediate and permanent, and works in an archived team too.
- Maintenance mode applies: changes are refused with `503` while it is on.

| Answer | Means |
|---|---|
| `401 unauthorized` | Unknown, revoked, expired or stopped key. The answer does not say which |
| `403 forbidden` | Not something this key may do |
| `403 feature_disabled` | API keys are switched off |
| `404 not_found` | Not there, or another team's |
| `429 rate_limited` | Too many requests; wait as long as `Retry-After` says |
| `429 plan_limit` | The team has used the requests its plan gives for this month (UTC). `Retry-After` says when the next begins |

After 30 refused keys in a minute from one network address, further keys from that address are answered `429` until the
minute is over.

**Keep keys secret.** Put them in your system's secret store, never in a page, an app that people install, or a
repository. Give each system its own key with only what it needs, and revoke one that may have been seen.

## Webhooks

### Add one

Team → Webhooks → Add webhook: an `https` address on the public internet, and the events to send there. You are asked for
your password. **The signing secret is shown once** (it can be replaced). A team has at most 10 webhooks.

### What arrives

A `POST` with a JSON body:

```json
{
  "id": "019b7a1c-4c1e-7c2a-9b0e-2f6d1a7c9e10",
  "type": "team.member_role_changed",
  "createdAt": "2026-11-29T09:30:00Z",
  "teamId": "019b79f0-1111-7000-8000-000000000001",
  "actorId": "019b79f0-2222-7000-8000-000000000002",
  "data": {
    "target": { "type": "member", "id": "019b79f0-3333-7000-8000-000000000003" },
    "details": { "roleId": "019b79f0-4444-7000-8000-000000000004", "from": "019b79f0-5555-7000-8000-000000000005" }
  }
}
```

| Field | |
|---|---|
| `id` | The event. The same for every webhook told of it, and when it is sent again |
| `type` | What happened |
| `actorId` | The user who did it (for a key, its maker); `null` if the application did it itself |
| `data.target` | What it happened to |
| `data.details` | Only ids, amounts, numbers and states: `roleId`, `from`, `byAdministrator`, `number`, `invoice`, `totalMinor`, `amountMinor`, `priceMinor`, `currency`, `status`, `plan`, `refunds`. Each is there only when it applies |

Names, email addresses and text people wrote are **not** sent. Ask the API for them with a key that may read them.

| Header | |
|---|---|
| `Webhook-Event` | The type |
| `Webhook-Delivery` | This delivery: different for each webhook and each time it is sent again |
| `Webhook-Signature` | `t=<seconds>,v1=<signature>` |

### Events

| Type | When | Who can choose it needs |
|---|---|---|
| `team.updated`, `team.archived`, `team.restored` | The team changes | viewing the team |
| `team.ownership_transferred` | It has a new owner | viewing members |
| `team.member_added`, `team.member_role_changed`, `team.member_suspended`, `team.member_reactivated`, `team.member_removed`, `team.member_left` | Membership changes | viewing members |
| `team.member_invited`, `team.invitation_accepted`, `team.invitation_rejected`, `team.invitation_cancelled` | Invitations | viewing members |
| `billing.subscription_started`, `billing.subscription_cancelled` | The plan | viewing the plan |
| `billing.invoice_issued`, `billing.invoice_cancelled` | Invoices | viewing invoices |
| `billing.payment_recorded`, `billing.payment_received`, `billing.payment_failed`, `billing.payment_refunded`, `billing.payment_cancelled` | Payments | viewing payments |
| `webhook.ping` | Someone pressed *Send a test* | – |

### Check the signature

The signature is HMAC-SHA256, keyed with the **whole secret as written** (including `whsec_`), of the time `t`, a full
stop, and the **body exactly as received**, in hexadecimal. Check it before reading the body, refuse a time more than
five minutes from yours, and compare in constant time.

Node.js:

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

// body is the raw bytes or string received, not parsed JSON.
export function verify(secret, header, body, now = Date.now() / 1000) {
  const { t, v1 = '' } = Object.fromEntries(header.split(',').map((part) => part.split('=')))
  if (!(Math.abs(now - Number(t)) <= 300)) return false
  const expected = createHmac('sha256', secret).update(`${t}.`).update(body).digest()
  const given = Buffer.from(v1, 'hex')
  return given.length === expected.length && timingSafeEqual(given, expected)
}
```

Python:

```python
import hashlib, hmac, time

def verify(secret: str, header: str, body: bytes, now: float | None = None) -> bool:
    parts = dict(part.split("=", 1) for part in header.split(",") if "=" in part)
    try:
        sent = int(parts["t"])
    except (KeyError, ValueError):
        return False
    if abs((now or time.time()) - sent) > 300:
        return False
    expected = hmac.new(secret.encode(), f"{parts['t']}.".encode() + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, parts.get("v1", ""))
```

To try your code: with the secret `whsec_example`, the time `1767225600` and the body
`{"id":"019b7a1c-0000-7000-8000-000000000000","type":"webhook.ping"}`, the header is

```text
t=1767225600,v1=b5f214a8d6b8a4c5992cfd8af5a64b6869c7bd925191c13d0fe487f1b311459f
```

(pass `1767225600` as "now", or the five-minute check refuses it).

### Answering, retries and history

- Answer with any `2xx` within 10 seconds. Store the message and do the work afterwards.
- Anything else, including a redirect (never followed), is tried again after 30 seconds, 2 minutes, 10 minutes, 1 hour
  and 6 hours: six tries in all, then it is given up.
- A message can arrive **more than once** and **out of order**. Remember the `id`s you have handled.
- Messages are sent by the worker within seconds of the change.
- The webhook's page lists what was sent for 30 days, with the status your system answered. What it answered is not
  kept. *Send again* repeats a message with the same `id`.

### When nothing is sent

- The webhook, or the `integrations` feature, is switched off. Events that happen while the feature is off are not kept.
- **Whoever last set the webhook up** can no longer manage webhooks, or may no longer see what the event is about, or has
  left. The webhook shows *Stopped*; someone who may do both saves it again (*Take over*).
- The team was deleted.

An archived team's events are still sent.

### Which addresses are accepted

Only `https`, without a user name or password in the address, and only to the public internet: private, loopback and
link-local addresses are refused when saving and again when connecting, so that a webhook cannot be used to reach inside
the server's own network. The worker needs a way out to the receivers.

**On your own machine** set `WEBHOOKS_ALLOW_PRIVATE=true` to allow `http` and private addresses; from the containers your
machine is `http://host.docker.internal:PORT`. Production refuses to start with it.

## Where it is

| What | Where |
|---|---|
| Keys | `backend-go/internal/modules/integrations/apikeys`; the addresses a key may call are listed in `apikeys.go`, and a module lists its own |
| Webhooks | `backend-go/internal/modules/integrations/webhooks`: events in `events.go`, signing in `sign.go`, sending in `deliver.go` |
| Safe outgoing requests | `backend-go/internal/platform/outbound` |
| Screens | `frontend/src/modules/integrations` |
| Tables | `api_keys`, `webhooks`, `webhook_deliveries`; signing secrets are encrypted |
| Tests | `internal/app/module_integrations_{keys,webhooks}_test.go`, `modules/integrations/webhooks/sign_test.go`, `platform/outbound`, and `test/` and `e2e/` in the screens' folder |

To open another address to keys, add it to `teamAddresses` in `apikeys.go`, or to what a module opens (`Programs`). To
add an event, add it to `teamEvents` in `events.go`, or to a module's, with the permission it needs, record the action
in the audit log for the team, add the screen's wording, and update this page.

## Not here

- Keys that belong to the platform or to a person rather than a team.
- A way to see how many requests a team has made this month. A plan can limit requests, keys and webhooks
  ([BILLING.md](BILLING.md#plan-limits)).
- Choosing which network addresses may use a key.
- Two signing secrets at once while changing one.
