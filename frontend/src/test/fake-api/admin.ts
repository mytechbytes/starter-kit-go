// Administration, as the stand-in server keeps it: the rules a screen can run into. The server's own tests are in
// the server's folder.
import type { AuditEntry, DashboardData, Role, RoleHolder, Settings, UserDetail } from '@/api/schema'

import { type Context, type Database, type FakeUser, done, invalid, newId, now, ok, optional, refuse, viewable, word, planning } from './kit'
import { queryList } from './query'
import { forgetPerson, ownsWithOthers, removeTeam, rolesOf, shared, teamPermissions } from './teams'

/** What the administration routes have in common with the rest of the stand-in. */
export interface Helpers {
  addUser: (db: Database, name: string, email: string, roleId: string, status: 'invited') => FakeUser
  send: (db: Database, userId: string, kind: 'invite' | 'reset' | 'verify' | 'confirm' | 'recover', to?: string) => void
  forget: (db: Database, ids: string[]) => void
  withNames: (db: Database, user: FakeUser) => FakeUser
  permissionsOf: (db: Database, user: FakeUser) => string[]
  securityOf: (userId: string) => { twoStep: boolean }
  protect: (userId: string, change: { twoStep: boolean }) => void
  proven: (db: Database, user: FakeUser, password: unknown) => void
}

type Route = [Context['request']['method'], string, (context: Context) => ReturnType<typeof ok>]

const query = (context: Context) => context.request.query ?? {}
const missing = (what: string) => refuse(404, `No such ${what}.`, undefined, 'not_found')
const platform = (permissions: string[]) => permissions.filter((p) => p.startsWith('platform:'))

/** Messages sent or waiting. */
const deliveries = [
  {
    id: 'd1', createdAt: '2026-11-28T09:00:00Z', channel: 'email', destination: 'viewer@example.com', event: 'auth.reset_password',
    name: 'Reset a password', userId: 'u3', userName: 'Leo Martins', status: 'sent', attempts: 1, lastError: '', sentAt: '2026-11-28T09:00:05Z',
  },
  {
    id: 'd2', createdAt: '2026-11-27T09:00:00Z', channel: 'sms', destination: '+919000000000', event: 'auth.sign_in_code',
    name: 'Code for a mobile number', userId: null, userName: '', status: 'failed', attempts: 5, lastError: 'the provider refused the number', sentAt: null,
  },
]

/** The record of what happened, newest first. Tests read it; what is done is added to it. */
const seeded: AuditEntry[] = [
  {
    id: 'au1', action: 'user.suspended', description: 'suspended an account', actor: 'Priya Menon', actorId: 'u2', targetName: 'Asha Okafor',
    targetType: 'user', targetId: 'u4', category: 'account', teamId: null, teamName: '', ip: '198.51.100.7', device: 'Chrome on macOS',
    metadata: {}, at: '2026-11-27T10:00:00Z',
  },
  {
    id: 'au2', action: 'settings.changed', description: 'changed the platform settings', actor: 'Sam Taylor', actorId: 'u1', targetName: '',
    targetType: 'settings', targetId: null, category: 'admin', teamId: null, teamName: '', ip: '198.51.100.7', device: 'Chrome on macOS',
    metadata: { changed: ['workspace_name'] }, at: '2026-11-20T09:00:00Z',
  },
  {
    id: 'au3', action: 'billing.payment_recorded', description: 'recorded a payment', actor: 'Sam Taylor', actorId: 'u1', targetName: '',
    targetType: 'payment', targetId: 'pay-1', category: 'billing', teamId: 't1', teamName: 'Design', ip: '198.51.100.7', device: 'Chrome on macOS',
    metadata: { amountMinor: 2000, currency: 'USD' }, at: '2026-11-02T10:00:00Z',
  },
]

export function adminRoutes({ addUser, send, forget, withNames, permissionsOf, securityOf, protect, proven }: Helpers): Route[] {
  /** A change to how someone else signs in: the permission, proof of who asks, and reach over the account. */
  const helping = ({ db, params, body, me }: Context) => {
    const self = me('platform:users.user.recover')
    if (params[0] === self.id) refuse(403, 'You cannot do this to your own account.')
    proven(db, self, body.currentPassword)
    return reach(db, self, params[0])
  }
  const roleOf = (db: Database, id: string) => db.roles.find((r) => r.id === id)
  const teamRole = (db: Database, r: (typeof shared)[number]): Role => ({
    id: r.id, name: r.name, description: r.description, system: r.id.startsWith('team-'), locked: r.locked, scope: 'team',
    permissions: r.permissions, userCount: db.teams.flatMap((t) => t.members).filter((m) => m.roleId === r.id && m.status !== 'removed').length,
  })
  const platformRole = (db: Database, r: Role): Role => ({ ...r, userCount: db.users.filter((u) => u.roleId === r.id).length })
  const roles = (db: Database) => [...db.roles.map((r) => platformRole(db, r)), ...shared.map((r) => teamRole(db, r))]
  const findRole = (db: Database, id: string) => roles(db).find((r) => r.id === id) ?? missing('role')
  const catalogue = (db: Database) => [
    ...db.permissions.filter((p) => p.scope !== 'team'),
    ...teamPermissions.map((p) => ({ key: p.permission, label: p.label, group: p.module[0].toUpperCase() + p.module.slice(1), scope: 'team' as const })),
  ]
  const reaches = (db: Database, me: FakeUser, permissions: string[]) => platform(permissions).every((p) => permissionsOf(db, me).includes(p))

  /** The account to change, refusing one that can do more than the caller. */
  function reach(db: Database, me: FakeUser, id: string) {
    const target = db.users.find((u) => u.id === id) ?? missing('user')
    if (target.id !== me.id && !reaches(db, me, permissionsOf(db, target))) {
      refuse(403, 'This person can do more than you can, so you cannot change their account.')
    }
    return target
  }

  function grantable(db: Database, me: FakeUser, roleId: unknown) {
    const role = roleOf(db, String(roleId)) ?? invalid('roleId', 'Choose a role.')
    if (!reaches(db, me, role.permissions)) invalid('roleId', 'You can give only a role that does nothing you cannot do yourself.')
    return role.id
  }

  function freeEmail(db: Database, value: unknown, except?: string) {
    const email = word(value, 'email', 'an email address', 200)
    if (!/^\S+@\S+\.\S+$/.test(email)) invalid('email', 'Enter a valid email address.')
    if (db.users.some((u) => u.id !== except && u.email.toLowerCase() === email.toLowerCase())) invalid('email', 'Another account uses this address.')
    return email
  }

  function detail(db: Database, me: FakeUser, user: FakeUser): UserDetail {
    const profile = db.profiles[user.id]
    const invited = user.status === 'invited'
    return {
      user: withNames(db, user),
      firstName: profile?.firstName || user.name.split(' ')[0],
      lastName: profile?.lastName || user.name.split(' ').slice(1).join(' '),
      company: profile?.company ?? null,
      timezone: profile?.timezone ?? 'UTC',
      language: profile?.language ?? 'en',
      country: profile?.country ?? null,
      manageable: user.id !== me.id && reaches(db, me, permissionsOf(db, user)),
      viewable: viewable(db, me, user),
      twoStep: securityOf(user.id).twoStep,
      providers: [],
      consents: invited ? [] : [{ document: 'terms', version: '1', acceptedAt: user.createdAt }],
      registration: {
        addedBy: invited ? 'Sam Taylor' : '', invitedAt: invited ? user.createdAt : null, invitationExpiresAt: invited ? '2036-01-01T00:00:00Z' : null,
        acceptedAt: null, firstMethod: invited ? '' : 'password', firstSignInAt: invited ? null : user.createdAt,
        emailVerifiedAt: user.emailVerified ? user.createdAt : null, phoneVerifiedAt: null,
      },
    }
  }

  function act(db: Database, me: FakeUser, action: string, ids: string[]) {
    // All of them, or none: the draft is thrown away on a refusal.
    for (const id of ids) {
      const target = reach(db, me, id)
      if (target.id === me.id) refuse(403, 'You cannot do this to your own account.')
      const named = (message: string) => (ids.length > 1 ? `${target.name}: ${message}` : message)
      const move = (from: string[], to: FakeUser['status'], cannot: string) => {
        if (!from.includes(target.status)) refuse(409, named(cannot))
        target.status = to
        if (to !== 'active') db.mail = db.mail.filter((m) => m.userId !== target.id)
      }
      if (action === 'activate') move(['suspended', 'deactivated'], 'active', 'Only a suspended or deactivated account can be activated.')
      else if (action === 'suspend') move(['active'], 'suspended', 'Only an active account can be suspended.')
      else if (action === 'deactivate') move(['active', 'suspended'], 'deactivated', 'Only an active or suspended account can be deactivated.')
      else if (action === 'delete') {
        const owned = ownsWithOthers(db, target.id)
        if (owned) refuse(409, named(`This person owns ${owned}, which others belong to. Hand it to someone else first.`))
        db.deleted.push({ user: { ...target }, deletedAt: now() })
        forgetPerson(db, target.id)
        forget(db, [target.id]) // nothing of theirs is left for someone who later takes the same address
      } else if (action === 'invite') {
        if (target.status !== 'invited') refuse(409, named('This account is not waiting for an invitation.'))
        send(db, target.id, 'invite')
      } else if (action === 'password-reset') {
        if (target.status !== 'active') refuse(409, 'A link can be sent only to an active account with an email address.')
        send(db, target.id, 'reset')
      } else if (action === 'confirmation') send(db, target.id, 'verify')
    }
    return ids.length
  }

  const holders = (db: Database, teamId?: string, roleId?: string) =>
    db.teams.flatMap((t) =>
      t.members
        .filter((m) => m.status !== 'removed' && (!teamId || t.id === teamId) && (!roleId || m.roleId === roleId))
        .map((m) => {
          const user = db.users.find((u) => u.id === m.userId)!
          return { userId: user.id, name: user.name, email: user.email, status: m.status, teamId: t.id, teamName: t.name, memberId: m.id }
        }))

  const listHolders = (context: Context, rows: RoleHolder[]) =>
    ok(queryList(rows, query(context), { text: (h) => `${h.name} ${h.email}`, sorts: { name: (h) => h.name, team: (h) => h.teamName } }))

  const teamView = (db: Database, t: Database['teams'][number]) => {
    const owner = db.users.find((u) => u.id === t.ownerId)
    return {
      id: t.id, name: t.name, description: t.description ?? '', ownerId: t.ownerId, ownerName: owner?.name ?? '', ownerEmail: owner?.email ?? '',
      memberCount: t.members.filter((m) => m.status === 'active').length, isPersonal: t.isPersonal, planName: planning.nameOf(db, t.id),
      archivedAt: t.archivedAt, createdAt: t.createdAt,
    }
  }
  const anyTeam = (db: Database, id: string) => db.teams.find((t) => t.id === id) ?? missing('team')
  const shaped = (db: Database, id: string) => {
    const team = anyTeam(db, id)
    if (team.isPersonal) refuse(409, 'A personal team cannot be changed this way. It stays as long as its person’s account does.')
    return team
  }

  const roleName = (db: Database, value: unknown, scope: Role['scope'], except?: string) => {
    const name = word(value, 'name', 'a name', 40)
    if (roles(db).some((r) => r.scope === scope && r.id !== except && r.name.toLowerCase() === name.toLowerCase())) invalid('name', 'A role of this name exists.')
    return name
  }

  const userRoute = (action: string, needs: string): Route => [
    'POST',
    `/admin/users/:id/${action}`,
    ({ db, params, me }) => {
      act(db, me(needs), action, [params[0]])
      return done
    },
  ]

  return [
    ['GET', '/admin/users', (context) => {
      context.me('platform:users.user.read')
      const rows = context.db.users.map((u) => withNames(context.db, u))
      return ok(queryList(rows, query(context), {
        text: (u) => `${u.name} ${u.email}`,
        filters: { role: (u) => u.roleId ?? '', status: (u) => u.status },
        sorts: { name: (u) => u.name, roleName: (u) => u.roleName, status: (u) => u.status, lastActiveAt: (u) => u.lastActiveAt, createdAt: (u) => u.createdAt },
      }))
    }],
    ['GET', '/admin/users/:id', ({ db, params, me }) => {
      const self = me('platform:users.user.read')
      return ok(detail(db, self, db.users.find((u) => u.id === params[0]) ?? missing('user')))
    }],
    ['POST', '/admin/users', ({ db, body, me }) => {
      const self = me('platform:users.user.create')
      const name = word(body.name, 'name', 'a name')
      const email = freeEmail(db, body.email)
      const made = addUser(db, name, email, grantable(db, self, body.roleId || db.settings.defaultPlatformRoleId), 'invited')
      send(db, made.id, 'invite')
      return ok(detail(db, self, made), 201)
    }],
    ['PATCH', '/admin/users/:id', ({ db, params, body, me }) => {
      const self = me('platform:users.user.update')
      const target = reach(db, self, params[0])
      const name = word(body.name, 'name', 'a display name')
      if (body.roleId && body.roleId !== target.roleId) {
        if (target.id === self.id) invalid('roleId', 'You cannot change your own role.')
        target.roleId = grantable(db, self, body.roleId)
      }
      Object.assign(target, { name, jobTitle: optional(body.jobTitle) })
      let proposed = false
      const email = String(body.email ?? '').trim()
      if (email.toLowerCase() !== target.email.toLowerCase()) {
        if (target.id === self.id) invalid('email', 'Change your own address under Security.')
        freeEmail(db, email, target.id)
        if (target.status === 'invited') {
          // Links sent to the old address stop working.
          db.mail = db.mail.filter((m) => m.userId !== target.id)
          target.email = email
          send(db, target.id, 'invite')
        } else if (target.status === 'active') proposed = true
        else invalid('email', `The address of this account cannot be changed while it is ${target.status}.`)
      }
      return ok({ ...detail(db, self, target), emailProposed: proposed })
    }],
    ['DELETE', '/admin/users/:id', ({ db, params, me }) => {
      act(db, me('platform:users.user.delete'), 'delete', [params[0]])
      return done
    }],
    ...['activate', 'suspend', 'deactivate', 'invite', 'password-reset', 'confirmation', 'sign-out'].map((a) => userRoute(a, 'platform:users.user.update')),
    ['POST', '/admin/users/:id/two-step-off', (context) => {
      const target = helping(context)
      if (!securityOf(target.id).twoStep) refuse(409, 'Two-step verification is not on for this account.')
      protect(target.id, { twoStep: false })
      return done
    }],
    ['POST', '/admin/users/:id/recovery', (context) => {
      const email = String(context.body.email ?? '').trim()
      const target = helping(context)
      if (target.status !== 'active') refuse(409, 'Only an active account can be recovered.')
      if (email.toLowerCase() === target.email.toLowerCase()) invalid('email', 'This is their address already. A password reset can be sent to it.')
      freeEmail(context.db, email, target.id)
      send(context.db, target.id, 'recover', email)
      return done
    }],
    ['POST', '/admin/users/bulk', ({ db, body, me }) => {
      const action = String(body.action)
      if (!['activate', 'suspend', 'deactivate', 'delete', 'invite'].includes(action)) invalid('action', 'Choose what to do.')
      const self = me(action === 'delete' ? 'platform:users.user.delete' : 'platform:users.user.update')
      return ok({ changed: act(db, self, action, Array.isArray(body.ids) ? body.ids.map(String) : []) })
    }],
    ['GET', '/admin/users/:id/teams', ({ db, params, me }) => {
      me('platform:users.user.read')
      return ok({
        items: db.teams.flatMap((t) =>
          t.members.filter((m) => m.userId === params[0] && m.status !== 'removed').map((m) => ({
            memberId: m.id, teamId: t.id, teamName: t.name, roleName: shared.find((r) => r.id === m.roleId)?.name ?? '', status: m.status,
            isOwner: t.ownerId === params[0], isPersonal: t.isPersonal, joinedAt: m.joinedAt, archivedAt: t.archivedAt,
          }))),
      })
    }],
    ['GET', '/admin/users/:id/sessions', ({ me }) => {
      me('platform:users.user.read')
      return ok({
        items: [{ id: 's9', current: false, method: 'password', browser: 'Firefox', os: 'Linux', device: 'Desktop', ip: '192.0.2.4', remember: false, createdAt: '2026-11-26T08:00:00Z', lastActiveAt: '2026-11-27T09:00:00Z' }],
      })
    }],
    ['GET', '/admin/users/:id/activity', (context) => {
      context.me('platform:users.user.read')
      const rows = seeded.filter((e) => e.targetId === context.params[0] || e.actorId === context.params[0])
      return ok(queryList(rows.map(({ id, action, description, actor, targetName, at }) => ({ id, action, description, actor, targetName, at })), query(context), { text: () => '', sorts: { at: (e) => e.at } }))
    }],

    ['GET', '/admin/permissions', ({ db, me }) => {
      me('platform:authorization.permission.read')
      return ok({ items: catalogue(db) })
    }],
    ['GET', '/admin/roles', (context) => {
      context.me('platform:authorization.role.read')
      return ok(queryList(roles(context.db), query(context), {
        text: (r) => `${r.name} ${r.description}`,
        filters: { scope: (r) => r.scope },
        sorts: { name: (r) => r.name, userCount: (r) => r.userCount },
      }))
    }],
    ['GET', '/admin/roles/:id', ({ db, params, me }) => {
      me('platform:authorization.role.read')
      return ok(findRole(db, params[0]))
    }],
    ['GET', '/admin/roles/:id/members', (context) => {
      context.me('platform:authorization.role.read')
      const role = findRole(context.db, context.params[0])
      if (role.scope === 'team') return listHolders(context, holders(context.db, undefined, role.id))
      return listHolders(context, context.db.users.filter((u) => u.roleId === role.id).map((u) => ({
        userId: u.id, name: u.name, email: u.email, status: u.status, teamId: null, teamName: '', memberId: null,
      })))
    }],
    ['POST', '/admin/roles', ({ db, body, me }) => {
      me('platform:authorization.role.create')
      const scope = body.scope === 'team' ? 'team' : 'platform'
      const made = { id: newId('r'), name: roleName(db, body.name, scope), description: optional(body.description) ?? '' }
      if (scope === 'team') shared.push({ ...made, locked: false, permissions: ['team:teams.team.read'] })
      else db.roles.push({ ...made, system: false, locked: false, scope, permissions: [], userCount: 0 })
      return ok(findRole(db, made.id), 201)
    }],
    ['PATCH', '/admin/roles/:id', ({ db, params, body, me }) => {
      me('platform:authorization.role.update')
      const role = findRole(db, params[0])
      const name = roleName(db, body.name, role.scope, role.id)
      if (role.system && name !== role.name) invalid('name', 'A built-in role keeps its name.')
      const kept = role.scope === 'team' ? shared.find((r) => r.id === role.id)! : roleOf(db, role.id)!
      Object.assign(kept, { name, description: optional(body.description) ?? '' })
      return ok(findRole(db, role.id))
    }],
    ['DELETE', '/admin/roles/:id', ({ db, params, me }) => {
      me('platform:authorization.role.delete')
      const role = findRole(db, params[0])
      if (role.system) refuse(403, 'A built-in role cannot be deleted.')
      if ([db.settings.defaultPlatformRoleId, db.settings.defaultTeamRoleId, db.settings.formerOwnerRoleId].includes(role.id)) {
        refuse(409, 'The platform settings give this role to people. Choose another there first.')
      }
      if (role.userCount > 0) refuse(409, 'People still have this role. Give them another first.')
      db.roles = db.roles.filter((r) => r.id !== role.id)
      const at = shared.findIndex((r) => r.id === role.id)
      if (at >= 0) shared.splice(at, 1)
      return done
    }],
    ['PUT', '/admin/roles/:id/permissions', ({ db, params, body, me }) => {
      const self = me('platform:authorization.role.update')
      const role = findRole(db, params[0])
      if (role.locked) refuse(403, 'The permissions of this role are fixed.')
      if (role.id === self.roleId) refuse(403, 'You cannot change the role you hold.')
      const wanted = Array.isArray(body.permissions) ? [...new Set(body.permissions.map(String))] : invalid('permissions', 'Send the permissions.')
      const known = catalogue(db).map((p) => p.key)
      if (wanted.some((p) => !known.includes(p))) invalid('permissions', 'There is no such permission.')
      if (role.scope === 'platform') {
        if (!reaches(db, self, role.permissions)) refuse(403, 'This role can do more than you can, so you cannot change it.')
        if (!reaches(db, self, wanted)) invalid('permissions', 'You can give only permissions you have yourself.')
        if (role.id === db.settings.defaultPlatformRoleId && platform(wanted).length) invalid('permissions', 'Everyone who joins gets this role, so it cannot hold any platform permission.')
        roleOf(db, role.id)!.permissions = known.filter((p) => wanted.includes(p))
      } else shared.find((r) => r.id === role.id)!.permissions = known.filter((p) => wanted.includes(p))
      return ok(findRole(db, role.id))
    }],

    ['GET', '/admin/teams', (context) => {
      context.me('platform:teams.team.read')
      return ok(queryList(context.db.teams.map((t) => teamView(context.db, t)), query(context), {
        text: (t) => `${t.name} ${t.ownerName} ${t.ownerEmail}`,
        filters: { status: (t) => (t.archivedAt ? 'archived' : 'active') },
        sorts: { name: (t) => t.name, members: (t) => t.memberCount, createdAt: (t) => t.createdAt },
      }))
    }],
    ['GET', '/admin/teams/:id', ({ db, params, me }) => {
      me('platform:teams.team.read')
      return ok(teamView(db, anyTeam(db, params[0])))
    }],
    ['GET', '/admin/teams/:id/members', (context) => {
      context.me('platform:teams.team.read')
      return listHolders(context, holders(context.db, anyTeam(context.db, context.params[0]).id))
    }],
    ['POST', '/admin/teams/:id/archive', ({ db, params, me }) => {
      me('platform:teams.team.update')
      const team = shaped(db, params[0])
      team.archivedAt = now()
      planning.ended(db, team.id)
      return ok(teamView(db, team))
    }],
    ['POST', '/admin/teams/:id/restore', ({ db, params, me }) => {
      me('platform:teams.team.update')
      const team = shaped(db, params[0])
      team.archivedAt = null
      return ok(teamView(db, team))
    }],
    ['POST', '/admin/teams/:id/owner', ({ db, params, body, me }) => {
      me('platform:teams.team.update')
      const team = shaped(db, params[0])
      const next = team.members.find((m) => m.id === body.memberId && m.status === 'active' && m.userId !== team.ownerId)
        ?? invalid('memberId', 'Choose an active member other than the owner.')
      const former = team.members.find((m) => m.userId === team.ownerId)!
      former.roleId = db.settings.formerOwnerRoleId
      next.roleId = 'team-owner'
      team.ownerId = next.userId
      return ok(teamView(db, team))
    }],
    ['DELETE', '/admin/teams/:id', ({ db, params, me }) => {
      me('platform:teams.team.delete')
      const team = shaped(db, params[0])
      removeTeam(db, team)
      return done
    }],
    ['GET', '/admin/deleted-teams', (context) => {
      context.me('platform:teams.team.read')
      const { db } = context
      const owner = (id: string) => db.users.find((u) => u.id === id)
      const rows = db.deletedTeams.map(({ team, deletedAt }) => ({
        id: team.id, name: team.name, deletedAt, restorable: owner(team.ownerId) !== undefined,
        ownerName: owner(team.ownerId)?.name ?? db.deleted.find((d) => d.user.id === team.ownerId)?.user.name ?? '',
        memberCount: team.members.filter((m) => m.status !== 'removed').length,
      }))
      return ok(queryList(rows, query(context), { text: (t) => `${t.name} ${t.ownerName}`, sorts: { deletedAt: (t) => t.deletedAt, name: (t) => t.name } }))
    }],
    ['POST', '/admin/deleted-teams/:id/restore', ({ db, params, me }) => {
      me('platform:teams.team.restore')
      const kept = db.deletedTeams.find((d) => d.team.id === params[0]) ?? missing('team')
      if (!db.users.some((u) => u.id === kept.team.ownerId)) refuse(409, "The owner's account is deleted. Bring the account back first.")
      db.deletedTeams = db.deletedTeams.filter((d) => d !== kept)
      db.teams.push(kept.team)
      return done
    }],

    ['GET', '/admin/deleted-users', (context) => {
      context.me('platform:users.user.read')
      const rows = context.db.deleted.map(({ user, deletedAt }) => ({
        id: user.id, name: user.name, email: user.email, phone: user.phone ?? null, roleName: roleOf(context.db, user.roleId)?.name ?? '',
        deletedAt, restorable: user.status !== 'pending',
      }))
      return ok(queryList(rows, query(context), { text: (u) => `${u.name} ${u.email}`, sorts: { deletedAt: (u) => u.deletedAt, name: (u) => u.name } }))
    }],
    ['POST', '/admin/deleted-users/:id/restore', ({ db, params, me }) => {
      me('platform:users.user.delete')
      const kept = db.deleted.find((d) => d.user.id === params[0]) ?? missing('account')
      if (db.users.some((u) => u.email.toLowerCase() === kept.user.email.toLowerCase())) refuse(409, 'Another account now uses this address.')
      db.deleted = db.deleted.filter((d) => d !== kept)
      const user = { ...kept.user, status: kept.user.status === 'active' ? ('invited' as const) : kept.user.status }
      db.users.push(user)
      if (user.status === 'invited') send(db, user.id, 'invite')
      return done
    }],
    ['POST', '/admin/deleted-users/:id/erase', ({ db, params, body, me }) => {
      proven(db, me('platform:users.user.delete'), body.currentPassword)
      const kept = db.deleted.find((d) => d.user.id === params[0]) ?? missing('account')
      db.deleted = db.deleted.filter((d) => d !== kept)
      return done
    }],

    ['GET', '/admin/teams/:id/roles', ({ db, params, me }) => {
      me('platform:teams.team.read')
      return ok({ items: rolesOf(anyTeam(db, params[0])).filter((r) => !r.locked).map((r) => ({ id: r.id, name: r.name, shared: r.shared })) })
    }],
    ['POST', '/admin/teams/:id/members', ({ db, params, body, me }) => {
      const self = me('platform:teams.team.update')
      const team = shaped(db, params[0])
      const found = db.users.find((u) => u.email.toLowerCase() === String(body.email).toLowerCase() && u.status === 'active')
        ?? invalid('email', 'No active account has this address.')
      if (found.id === self.id) invalid('email', 'You cannot add yourself. Ask someone in the team to invite you.')
      const existing = team.members.find((m) => m.userId === found.id)
      if (existing && existing.status !== 'removed') invalid('email', 'This person is already in the team.')
      if (existing) Object.assign(existing, { status: 'active', roleId: String(body.roleId) })
      else team.members.push({ id: newId('m'), userId: found.id, roleId: String(body.roleId), status: 'active', joinedAt: now(), addedBy: self.id })
      return ok(teamView(db, team))
    }],
    ['DELETE', '/admin/teams/:id/members/:member', ({ db, params, me }) => {
      me('platform:teams.team.update')
      const team = shaped(db, params[0])
      const member = team.members.find((m) => m.id === params[1]) ?? missing('member')
      if (member.userId === team.ownerId) refuse(409, 'The owner stays until the team is handed to someone else.')
      member.status = 'removed'
      return ok(teamView(db, team))
    }],

    ['GET', '/admin/deliveries', (context) => {
      context.me('platform:notifications.delivery.read')
      return ok(queryList(deliveries, query(context), {
        text: (d) => `${d.destination} ${d.userName} ${d.event}`,
        filters: { status: (d) => d.status, channel: (d) => d.channel },
        sorts: { createdAt: (d) => d.createdAt },
      }))
    }],

    ['GET', '/admin/audit', (context) => {
      context.me('platform:audit.log.read')
      const { userId, from } = query(context)
      const rows = seeded.filter((e) => (!userId || e.targetId === userId || e.actorId === userId) && (!from || e.at >= from))
      return ok(queryList(rows, query(context), {
        text: (e) => `${e.action} ${e.actor} ${e.targetName} ${e.teamName}`,
        filters: { category: (e) => e.category },
        sorts: { at: (e) => e.at },
      }))
    }],

    ['GET', '/admin/settings', ({ db, me }) => {
      me('platform:settings.settings.read')
      return ok(db.settings)
    }],
    ['PUT', '/admin/settings', ({ db, body, me }) => {
      me('platform:settings.settings.update')
      const next = body as Settings
      word(next.workspaceName, 'workspaceName', 'a name')
      if (!/^\S+@\S+\.\S+$/.test(String(next.supportEmail))) invalid('supportEmail', 'Enter a valid email address.')
      const minutes = Number(next.sessionTimeoutMinutes)
      if (!Number.isInteger(minutes) || minutes < 5 || minutes > 1440) invalid('sessionTimeoutMinutes', 'Enter 5 to 1440 minutes.')
      const joining = roleOf(db, next.defaultPlatformRoleId)
      if (!joining || platform(joining.permissions).length) invalid('defaultPlatformRoleId', 'Everyone who joins gets this role, so it cannot hold any platform permission.')
      next.profileFields.forEach((f, i) => {
        if (f.key === 'taken') invalid(`profileFields.${i}.key`, 'The server keeps this key for itself.')
      })
      db.settings = next
      return ok(db.settings)
    }],

    ['GET', '/admin/dashboard', ({ db, request, me }) => {
      const self = me('platform:dashboard.dashboard.read')
      const may = (p: string) => permissionsOf(db, self).includes(p)
      const days = request.query?.range === '7d' ? 7 : request.query?.range === '90d' ? 90 : 30
      const dates = Array.from({ length: days }, (_, i) => new Date(Date.UTC(2026, 10, 28 - (days - 1 - i))).toISOString().slice(0, 10))
      const people = db.users.length
      const made: DashboardData = {
        totals: { users: people, activeUsers: db.users.filter((u) => u.status === 'active').length, teams: db.teams.filter((t) => !t.isPersonal).length, invitations: 3 },
        users: { trend: dates.map((_, i) => people - (days - 1 - i)), change: 12.5 },
        teams: { trend: dates.map(() => 2), change: -50 },
        registrations: dates.map((date, i) => ({ date, current: i === days - 1 ? 5 : 1, previous: 2 })),
        signIns: { total: days * 3, change: 18.7, days: dates.map((date) => ({ date, value: 3 })) },
        payments: planning.money(may('platform:billing.payment.read')),
        recentUsers: may('platform:users.user.read') ? [...db.users].sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 5).map((u) => withNames(db, u)) : null,
        activity: may('platform:audit.log.read') ? seeded.map(({ id, action, description, actor, targetName, at }) => ({ id, action, description, actor, targetName, at })) : null,
        largestTeams: may('platform:teams.team.read') ? db.teams.map((t) => ({ id: t.id, name: t.name, members: t.members.filter((m) => m.status === 'active').length })) : null,
        health: [
          { name: 'database', status: 'ok', detail: '' },
          { name: 'worker', status: 'down', detail: 'No worker has been heard from for a minute.' },
        ],
      }
      return ok(made)
    }],
  ]
}
