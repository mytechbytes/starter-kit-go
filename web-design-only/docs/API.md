# API contract

What the screens expect from a server. The exact shapes are the Zod schemas in
[`src/api/schema.ts`](../src/api/schema.ts); [`public/data.json`](../public/data.json) holds example records that
follow them. Every answer is checked, and a screen names the first field that differs.

## Conventions

- Base address: `VITE_API_URL`. JSON in and out. Dates and times are ISO 8601.
- Success: `200`, `201`, or `204` with no body.
- Refusal (400 and above): `{ "error": { "message": "…", "fields": { "email": "…" } } }`. `fields` is optional; each
  message appears at that input.
- `401` means not signed in: the app goes to the sign-in page. (A wrong password at `/auth/login` is also `401`.)
- `410` means a link from an email has expired or was already used.
- `403` means signed in but not allowed.

### Signing in

Either works:

| Way | Server | App |
|---|---|---|
| Cookie (safer) | Sets an `HttpOnly`, `Secure`, `SameSite` session cookie; sends no `token` | Sends cookies. The server should require the `X-Requested-With` header on changes, or its own CSRF check |
| Bearer token | Sends `token` from login and register | Keeps it for the browser tab and sends `Authorization: Bearer …` |

On another origin than the app, the server must allow that origin with credentials (CORS), and the app's
Content-Security-Policy must list it in `connect-src`. Refresh tokens are not handled.

### Lists

`?page=1&pageSize=10&sort=-name&q=text` and the list's filters. `sort` is a column, with `-` for descending.
Answer: `{ "items": [], "total": 0, "page": 1, "pageSize": 10 }`. `pageSize` is at most 100.

## Links sent by email

The server writes and sends these emails; the app only opens their links. Put the token after `#`, which browsers do not
send to any server:

| Email | Link | Sent when |
|---|---|---|
| New password | `https://your-app/reset-password#token=…` | `POST /auth/password/forgot` for an active account |
| Invitation | `https://your-app/accept-invitation#token=…` | `POST /users`, and `POST /users/bulk` with `invite` |

Tokens go back to the server only in request bodies. A user's `id` and role are never taken from the app when a link is
used: they come from the token.

## Endpoints

| Method and path | Body or query | Answer | Permission |
|---|---|---|---|
| `GET /auth/config` | | `{ allowRegistration }` | public |
| `POST /auth/login` | `{ email, password }` | Session, with optional `token` | public |
| `POST /auth/register` | `{ name, email, password }` | Session, with optional `token` | public |
| `POST /auth/logout` | | `204` | signed in |
| `GET /auth/me` | | Session: `{ user, permissions }` | signed in |
| `POST /auth/password/forgot` | `{ email }` | `204`, whether or not there is an account | public |
| `POST /auth/password/check` | `{ token }` | `{ email }` | public |
| `POST /auth/password/reset` | `{ token, password }` | `204` | public |
| `POST /auth/invitations/check` | `{ token }` | `{ email, name, roleName }` | public |
| `POST /auth/invitations/accept` | `{ token, name, password }` | Session, with optional `token` | public |
| `GET /profile` | | Profile: one's own details | signed in |
| `PATCH /profile` | `{ name, jobTitle, phone, address, city, postcode, dateOfBirth }`; empty is `null` | Profile | signed in |
| `GET /profile/jobs` | | `{ items: [JobRecord] }`, newest first | signed in |
| `POST /profile/jobs` | `{ department, division, manager, startDate, location }` | JobRecord | `users.update` |
| `PATCH /profile/jobs/:id` | the same | JobRecord | `users.update` |
| `DELETE /profile/jobs/:id` | | `204` | `users.update` |
| `GET /profile/compensation` | | `{ items: [Compensation] }`, newest first | signed in |
| `GET /profile/activity` | | `{ items: [ActivityEntry] }`, newest first | signed in |
| `GET /profile/preferences` | | AccountPreferences | signed in |
| `PATCH /profile/preferences` | AccountPreferences | AccountPreferences | signed in |
| `POST /profile/email` | `{ email, currentPassword }` | User | signed in |
| `POST /profile/password` | `{ currentPassword, newPassword }` | `204` | signed in |
| `GET /profile/export` | | any JSON object: the person's data | signed in |
| `POST /profile/deactivate` | `{ currentPassword }` | `204` | signed in |
| `POST /profile/delete` | `{ currentPassword }` | `204` | signed in |
| `GET /users` | list; filters `role`, `status`; sorts `name`, `roleName`, `status`, `lastActiveAt`, `createdAt` | list of User | `users.view` |
| `GET /users/:id` | | User | `users.view` |
| `POST /users` | `{ name, email, roleId }` | User | `users.create` |
| `PATCH /users/:id` | `{ name, email, roleId }` | User | `users.update` |
| `POST /users/bulk` | `{ action, ids }`; `enable`, `disable`, `invite`, `delete` | `{ changed }`; all or none | `users.update`; delete: `users.delete` |
| `GET /roles` | list; sorts `name`, `userCount` | list of Role | `roles.view` or `users.view` |
| `GET /roles/:id` | | Role | `roles.view` |
| `POST /roles` | `{ name, description }` | Role | `roles.create` |
| `PATCH /roles/:id` | `{ name, description }` | Role | `roles.update` |
| `DELETE /roles/:id` | | `204` | `roles.delete` |
| `PUT /roles/:id/permissions` | `{ permissions: [] }` | Role | `roles.update` |
| `GET /permissions` | | `{ items: [Permission] }` | `roles.view` |
| `GET /settings` | | Settings | `settings.view` |
| `PATCH /settings` | Settings | Settings | `settings.update` |
| `GET /notifications` | | `{ items: [Notification] }`, one's own | signed in |
| `POST /notifications/read` | `{ ids }` | `204` | signed in |
| `GET /dashboard` | `range=7d\|30d\|90d` | Dashboard | `dashboard.view` |

## Rules the server must enforce

The app only hides what a person may not do. Anyone can call the API directly, so the server must:

1. Check the permission on every request.
2. Never let anyone give a role, or a permission, with more access than their own, nor change a user who has more.
3. Refuse changes to one's own role, and disabling or deleting oneself.
4. Keep a `locked` role's permissions unchanged, so someone can always manage access; keep `system` roles' names, and
   do not delete them or roles that users still have.
5. Hash passwords, limit sign-in attempts, end the sessions of disabled users, and never put passwords in answers.
6. Respect `allowRegistration` and `sessionTimeoutMinutes`. The app does not sign people out by itself.

For links sent by email:

7. Make tokens long and random, store only their hashes, and let each work once: about an hour for a password, a few days
   for an invitation. A newer one replaces the older.
8. Answer `forgot` the same way, and about as quickly, for any address. Limit how often it and the token requests can be
   called.
9. Cancel links when the account is disabled or deleted or its email changes. Send invitations only to invited users.
10. After a password reset, end every session of that user.

For one's own account:

11. Every `/profile` request concerns the signed-in person only. Personal details (address, date of birth,
    compensation) never appear in user lists.
12. Ask for the password again before changing the email, deactivating or deleting, and refuse these for the last
    administrator. End the sessions afterwards.
13. Send a message to the old address when the email changes. This template does not verify the new one: do so on the
    server before relying on it.

## Permissions

The app uses these names: `dashboard.view`, `users.view`, `users.create`, `users.update`, `users.delete`,
`roles.view`, `roles.create`, `roles.update`, `roles.delete`, `settings.view`, `settings.update`. A server may add
more; they appear in the permission mapping. To guard a new page, give it a `permission` in `routes.tsx` and
`app.config.ts`.
