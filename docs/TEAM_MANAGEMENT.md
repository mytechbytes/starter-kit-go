# Team management

A team is an independent workspace. People belong to many teams and hold one role in each. There are no organizations
(decision D1 in [ARCHITECTURE.md](ARCHITECTURE.md#1-decisions)).

## Teams

| What | Rule |
|---|---|
| Personal team | Made at registration (setting `create_personal_team`). For one person: nobody joins it, and it cannot be archived, deleted, left or handed on |
| Creating | Anyone holding `own:teams.team.create`; at most 20 an hour. The creator is the owner |
| Name and address | Name up to 80 characters, description up to 500. The address (`slug`) is made from the name and stays when it is renamed |
| Logo | JPEG, PNG or WebP up to 5 MB; the middle square is kept at 256 pixels. Served to members and to holders of `platform:teams.team.read` |
| Settings | Default role for new invitations, and days to answer one (1–30, default 7) |
| Current team | Chosen with `POST /teams/{teamId}/switch`, kept with the session and carried to the next sign-in. It chooses what screens show and never gives access |
| Archive | Read-only: members can look, nothing can be changed, invitations cannot be accepted, and the team is not offered in the switcher. Its plan ends ([BILLING.md](BILLING.md)). Can be restored, without the plan |
| Delete | Needs proof that it is you. Soft delete: members lose access at once, open invitations are cancelled, the logo is removed, the plan ends, the name becomes free. Invoices and payments are kept |
| Hand on | Only the owner, with proof, to an active member. The former owner gets the role in setting `team_former_owner_role_id` (Team Admin) |
| Leave | Anyone but the owner |

"Proof" is the current password, or, for an account without one, a sign-in less than ten minutes old.

An account whose owner owns a team with other members cannot be deactivated or deleted until it is handed on. Teams
that are theirs alone are deleted with the account. A deleted team keeps its members and can be brought back by an
administrator ([SUPPORT.md](SUPPORT.md#deleted-teams)).

## Members

| Status | Meaning | Gives access |
|---|---|---|
| Active | | yes |
| Suspended | Kept in the team, shut out | no |
| Removed | Left or was removed. Listed only when asked for | no |
| Pending invitation | Asked, not answered | no |
| Invitation expired | Pending and past its time; worked out when read | no |

One person has one membership per team (a database constraint). Someone who returns reuses it. A team's plan may limit
how many members and open invitations it has ([BILLING.md](BILLING.md#plan-limits)).

### Joining

**By invitation** (`team:members.member.invite`), to any address:

1. A link is emailed. Only a hash of its token is stored; the token follows `#` and is sent only in request bodies.
2. The page shows the team, role and sender.
3. An address **with** an account signs in (password, then second step if on) and accepts. The account must use that
   address and have confirmed it. Someone who signs in another way signs in first, then opens the link again.
4. An address **without** an account creates one on the same page. The address is the invitation's and counts as
   confirmed. An unconfirmed registration for it is discarded. If registration is closed, this is refused.
5. Anyone holding the link may decline.

Someone signed in with the invited, confirmed address also finds the invitation under **Settings → Teams** and can
accept or decline it there, without the link.

A link works once. It stops working when it expires, is cancelled or sent again, when the team is archived or deleted,
and when **whoever sent it could no longer send it**: suspended, removed, their account disabled, or their role no
longer allowing that invitation. Suspending or removing someone also cancels what they sent.

**Added directly** (`team:members.member.create`), without being asked. By default only for people the one adding
already shares a team with (or sees as a platform user). Anyone else gets the same answer, "send an invitation
instead", whether or not the address has an account. This keeps the form from revealing who has an account and from
putting people into a stranger's team. Setting `team_direct_add` to `any` allows any confirmed, active account.

### Limits

| What | Limit |
|---|---|
| Invitations by one sender | 50 an hour |
| Invitations to one address | 6 a day, across all teams |
| Sending one invitation again | once a minute |
| Opening or answering links, from one address | 60 in 15 minutes |
| Adding directly | 60 an hour |

## Roles

Three roles are shared by every team: **Team Owner** (everything; fixed), **Team Admin** and **Member**. A team may
add up to 50 roles of its own from the team permissions.

Rules, enforced by the server inside the transaction that makes the change:

- Nobody gives a role, or puts a permission in one, that goes beyond what they hold.
- Nobody changes a member who can do more than they can, nor themself. The owner's membership changes only when
  ownership is handed on, and the owner's role is given no other way.
- Shared roles cannot be changed by a team. Nobody changes or deletes the role they hold, or one that can do more than
  they can.
- Transferring ownership is never part of a custom role.
- A role carries what it is no use without: every role views the team; anything about members includes viewing them;
  inviting, adding or changing members, or managing roles, includes viewing roles.
- A role cannot be deleted while a member or an open invitation has it. What removed members held is forgotten.
- A change applies at the holder's next request.

Platform administrators can add and remove members of any team, through `/admin` addresses
([ADMINISTRATION.md](ADMINISTRATION.md#teams)).

## Isolation

- Every address under `/teams/{teamId}` requires an active membership of that team. Others, platform administrators
  included, get `404`. A member without the permission gets `403`.
- Queries for a member, invitation or role name the team as well as the id.
- The database refuses a role on a membership or invitation of another team.

Tests walk **every route containing `{teamId}`** as an outsider, a platform administrator and a visitor, and check that
nothing changed; others try one team's ids through another team's addresses. A new team route is covered without
adding it to a list. See `backend-go/internal/app/teams_test.go`.

## API keys and webhooks

A team can let programs act in it and have its news sent to its own systems: [INTEGRATIONS.md](INTEGRATIONS.md).

## Messages

In the application and by email, as each person chooses ([NOTIFICATIONS.md](NOTIFICATIONS.md)): invitation accepted
(to the sender), added, removed, suspended, reactivated, role changed, ownership received. In the application only:
an invitation to someone who has an account, and "what your role may do changed". The invitation email is always sent.

## Where it is

| What | Where |
|---|---|
| Rules | `backend-go/internal/modules/teams` (`manage.go`, `members.go`, `invitations.go`) |
| Custom roles | `backend-go/internal/modules/rbac/teamroles.go` |
| Invited registration | `backend-go/internal/modules/auth/invited.go` |
| Tables | migration `000009_teams`; [DATABASE_DESIGN.md](DATABASE_DESIGN.md#teams) |
| Screens | `frontend/src/features/teams` |

## Extending

- **A new kind of team data:** give the table a `team_id`, guard its routes with `guard.RequireTeam`, and put the team
  id from `rbac.TeamFrom` in every query. If it must go when a team or account goes, add that to
  `teams.Service.discard` or `LeaveAll`.
- **A new team permission:** see [AUTHORIZATION_RBAC.md](AUTHORIZATION_RBAC.md#adding-a-permission). It appears in
  the roles screen by itself.
- **A change that must follow the rules above:** do it through `Service.change`, which locks the team and asks again
  what the caller holds.

## Not here

- Platform administrators can list, archive, restore, delete and hand on any team
  ([ADMINISTRATION.md](ADMINISTRATION.md#teams)), not add or remove its members.

Invitations answered, cancelled or run out are removed after 180 days ([DEPLOYMENT.md](DEPLOYMENT.md#old-records)).
