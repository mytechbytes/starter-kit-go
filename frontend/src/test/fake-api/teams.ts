// Teams, as the stand-in server keeps them: the rules a screen can run into. The server's own tests are in the server's folder.
import type { TeamInvitation, TeamPerson, TeamRole } from '@/api/schema'

import { type Context, type Database, type FakeUser, done, invalid, newId, now, ok, optional, refuse, word } from './kit'
import { tell } from './notifications'
import { queryList } from './query'

type Team = Database['teams'][number]
type Member = Team['members'][number]
type Invitation = Team['invitations'][number]

const DAY = 86_400_000

const catalogue = (
  [
    ['teams', 'team', 'read', 'View the team'],
    ['teams', 'team', 'update', 'Edit the team and its settings'],
    ['teams', 'team', 'delete', 'Archive or delete the team'],
    ['teams', 'ownership', 'update', 'Transfer ownership'],
    ['members', 'member', 'read', 'View members and invitations'],
    ['members', 'member', 'create', 'Add members'],
    ['members', 'member', 'invite', 'Invite members'],
    ['members', 'member', 'update', 'Change roles and suspend members'],
    ['members', 'member', 'remove', 'Remove members'],
    ['authorization', 'role', 'create', 'Add team roles'],
    ['authorization', 'role', 'read', 'View team roles'],
    ['authorization', 'role', 'update', 'Edit team roles'],
    ['authorization', 'role', 'delete', 'Delete team roles'],
    ['billing', 'subscription', 'read', 'View the plan'],
    ['billing', 'invoice', 'read', 'View invoices'],
    ['billing', 'payment', 'read', 'View payments'],
    ['billing', 'payment', 'create', 'Pay invoices online'],
    ['billing', 'details', 'update', 'Change billing details and automatic payment'],
    ['integrations', 'key', 'read', 'View API keys'],
    ['integrations', 'key', 'update', 'Create and revoke API keys'],
    ['integrations', 'webhook', 'read', 'View webhooks'],
    ['integrations', 'webhook', 'update', 'Set up webhooks'],
  ] as const
).map(([module, resource, action, label]) => ({ permission: `team:${module}.${resource}.${action}`, module, resource, action, label }))

const everything = catalogue.map((p) => p.permission)
const p = (names: string) => names.split(' ').map((name) => `team:${name}`)
const ownership = 'team:teams.ownership.update'

const builtIn = [
  { id: 'team-owner', name: 'Team Owner', description: 'Everything in the team.', locked: true, permissions: everything },
  {
    id: 'team-admin', name: 'Team Admin', description: 'Looks after the team and its members.', locked: false,
    permissions: p('teams.team.read teams.team.update members.member.read members.member.create members.member.invite members.member.update members.member.remove authorization.role.read billing.subscription.read billing.invoice.read billing.payment.read billing.payment.create integrations.key.read integrations.key.update integrations.webhook.read integrations.webhook.update'),
  },
  { id: 'team-member', name: 'Member', description: 'Takes part in the team.', locked: false, permissions: p('teams.team.read members.member.read authorization.role.read') },
]

/** The roles every team shares, which administrators may change. */
export let shared = structuredClone(builtIn)
export const teamPermissions = catalogue

export const rolesOf = (team: Team) => [
  ...shared.map((r) => ({ ...r, shared: true })),
  ...team.roles.map((r) => ({ ...r, locked: false, shared: false })),
]
const roleIn = (team: Team, id: string) => rolesOf(team).find((r) => r.id === id)

/** When someone was sent each invitation, so that a test can tell what the newest link to an address is. */
let sent: { email: string; token: string }[] = []

export function resetTeams() {
  shared = structuredClone(builtIn)
  sent = []
}

/** Deleting keeps the team, so that it can be brought back. */
export function removeTeam(db: Database, team: Team) {
  db.teams = db.teams.filter((t) => t.id !== team.id)
  db.deletedTeams.push({ team: { ...team, invitations: [], logoUrl: null }, deletedAt: now() })
}

/** The link in the newest invitation to this address, as an address of the application. */
export function invitationLink(email: string) {
  const mail = [...sent].reverse().find((m) => m.email === email.toLowerCase())
  return mail ? `/team-invitation#token=${mail.token}` : null
}

const membership = (team: Team, userId: string) => team.members.find((m) => m.userId === userId)
const activeIn = (team: Team, userId: string) => team.members.some((m) => m.userId === userId && m.status === 'active')

export function held(team: Team, userId: string): string[] {
  const member = membership(team, userId)
  if (member?.status !== 'active') return []
  const permissions = roleIn(team, member.roleId)?.permissions ?? []
  if (!team.archivedAt) return permissions
  return permissions.filter((x) => x.endsWith('.read') || x === 'team:teams.team.delete')
}

/** The part of the session that names teams. */
export function sessionTeams(db: Database, userId: string) {
  const mine = db.teams.filter((t) => activeIn(t, userId) && !t.archivedAt)
  const active = mine.find((t) => t.id === db.chosen[userId]) ?? mine[0]
  return {
    teams: mine.map((t) => {
      const role = roleIn(t, membership(t, userId)!.roleId)
      return { id: t.id, name: t.name, slug: t.slug, isPersonal: t.isPersonal, logoUrl: t.logoUrl, roleId: role?.id ?? null, roleName: role?.name ?? '' }
    }),
    activeTeamId: active?.id ?? null,
    teamPermissions: active ? held(active, userId) : [],
  }
}

/** The name of a team the person owns that others belong to, if any. */
export const ownsWithOthers = (db: Database, userId: string) =>
  db.teams.find((t) => t.ownerId === userId && t.members.some((m) => m.userId !== userId && m.status !== 'removed'))?.name

export function forgetPerson(db: Database, userId: string) {
  db.teams = db.teams.filter((t) => t.ownerId !== userId)
  for (const team of db.teams) team.members = team.members.filter((m) => m.userId !== userId)
}

function view(db: Database, team: Team, userId: string) {
  const member = membership(team, userId)!
  const role = roleIn(team, member.roleId)
  return {
    id: team.id, name: team.name, slug: team.slug, description: team.description, logoUrl: team.logoUrl, isPersonal: team.isPersonal,
    isOwner: team.ownerId === userId, ownerName: db.users.find((u) => u.id === team.ownerId)?.name ?? '', roleId: role?.id ?? null,
    roleName: role?.name ?? '', memberCount: team.members.filter((m) => m.status === 'active').length, archivedAt: team.archivedAt,
    joinedAt: member.joinedAt, createdAt: team.createdAt,
  }
}

const detail = (db: Database, team: Team, userId: string) => ({
  ...view(db, team, userId),
  memberId: membership(team, userId)!.id,
  permissions: held(team, userId),
  defaultRoleId: team.defaultRoleId && roleIn(team, team.defaultRoleId) ? team.defaultRoleId : 'team-member',
  invitationDays: team.invitationDays,
})

/** What the server's handlers have in common with the rest of the stand-in. */
export interface Helpers {
  proven: (db: Database, user: FakeUser, password: unknown) => void
  signIn: (db: Database, user: FakeUser, cookie: Context['cookie']) => ReturnType<typeof ok>
  addUser: (db: Database, name: string, email: string, roleId: string, status: 'active') => FakeUser
}

interface InTeam extends Context {
  team: Team
  self: FakeUser
  can: Set<string>
}

type Route = [Context['request']['method'], string, (context: Context) => ReturnType<typeof ok>]

/** An address of one team: only its active members find it, and only with the permission. */
export function inTeam(needs: string, handle: (context: InTeam) => ReturnType<typeof ok>) {
  return (context: Context) => {
    const self = context.me()
    const team = context.db.teams.find((t) => t.id === context.params[0])
    if (!team || !activeIn(team, self.id)) return refuse(404, 'There is nothing at this address.', undefined, 'not_found')
    const can = new Set(held(team, self.id))
    if (!can.has(`team:${needs}`)) return refuse(403, 'You do not have permission to do this.', undefined, 'forbidden')
    return handle({ ...context, team, self, can })
  }
}

const covers = (can: Set<string>, permissions: string[]) => permissions.every((x) => can.has(x))

function assignable({ team, can }: InTeam, roleId: unknown) {
  const role = roleIn(team, String(roleId)) ?? invalid('roleId', 'Choose a role of this team.')
  if (role.locked) invalid('roleId', 'This role passes only with ownership.')
  if (!covers(can, role.permissions)) invalid('roleId', 'You can give only a role that does nothing you cannot do yourself.')
  return role.id
}

const manageableBy = (team: Team, can: Set<string>, selfId: string, m: Member) =>
  m.userId !== selfId && m.userId !== team.ownerId && m.status !== 'removed' && covers(can, roleIn(team, m.roleId)?.permissions ?? [])

function managed(context: InTeam) {
  const { team, params, self, can } = context
  const member = team.members.find((m) => m.id === params[1]) ?? refuse(404, 'There is nothing at this address.')
  if (member.status === 'removed') refuse(409, 'This person is no longer in the team.')
  if (!manageableBy(team, can, self.id, member)) refuse(403, 'You cannot change this membership.')
  return member
}

const expired = (i: Invitation) => i.status === 'pending' && Date.parse(i.expiresAt) <= Date.now()
const standing = (i: Invitation) => (expired(i) ? 'expired' : i.status)

function memberPerson({ db, team, can, self }: InTeam, m: Member): TeamPerson {
  const user = db.users.find((u) => u.id === m.userId)!
  return {
    id: m.id, kind: 'member', userId: user.id, name: user.name, email: user.email, avatarUrl: user.avatarUrl, status: m.status,
    roleId: m.roleId, roleName: roleIn(team, m.roleId)?.name ?? '', isOwner: team.ownerId === user.id, isYou: user.id === self.id,
    manageable: manageableBy(team, can, self.id, m), joinedAt: m.joinedAt, expiresAt: null, suspendedAt: null, removedAt: null,
    addedBy: db.users.find((u) => u.id === m.addedBy)?.name ?? '', lastActiveAt: user.lastActiveAt,
  }
}

const invitedPerson = ({ db, team }: InTeam, i: Invitation): TeamPerson => ({
  id: i.id, kind: 'invitation', userId: null, name: '', email: i.email, avatarUrl: null, status: expired(i) ? 'expired' : 'invited',
  roleId: i.roleId, roleName: roleIn(team, i.roleId)?.name ?? '', isOwner: false, isYou: false, manageable: false, joinedAt: null,
  expiresAt: i.expiresAt, suspendedAt: null, removedAt: null, addedBy: db.users.find((u) => u.id === i.invitedBy)?.name ?? '', lastActiveAt: null,
})

function invitationView({ db, team }: InTeam, i: Invitation): TeamInvitation {
  return {
    id: i.id, email: i.email, roleId: i.roleId, roleName: roleIn(team, i.roleId)?.name ?? '', status: standing(i),
    invitedBy: db.users.find((u) => u.id === i.invitedBy)?.name ?? '', expiresAt: i.expiresAt, sentCount: i.sentCount,
    lastSentAt: i.lastSentAt, respondedAt: i.respondedAt, createdAt: i.createdAt,
  }
}

function roleView({ team, can, self }: InTeam, r: ReturnType<typeof rolesOf>[number]): TeamRole {
  const mine = membership(team, self.id)!.roleId === r.id
  const changeable = !r.shared && !mine && covers(can, r.permissions)
  return {
    id: r.id, name: r.name, description: r.description, isShared: r.shared, isLocked: r.locked, permissions: r.permissions,
    memberCount: team.members.filter((m) => m.roleId === r.id && m.status !== 'removed').length,
    assignable: !r.locked && covers(can, r.permissions), editable: changeable && can.has('team:authorization.role.update'),
    deletable: changeable && can.has('team:authorization.role.delete'),
  }
}

/** The permissions chosen, with those they are no use without. */
function completed(chosen: string[]) {
  const set = new Set([...chosen, 'team:teams.team.read'])
  if (chosen.some((x) => x.startsWith('team:members.'))) set.add('team:members.member.read')
  if (chosen.some((x) => /members\.member\.(invite|create|update)$|authorization\.role\./.test(x))) set.add('team:authorization.role.read')
  return everything.filter((x) => set.has(x))
}

function roleInput(context: InTeam, except?: string) {
  const name = word(context.body.name, 'name', 'a name', 40)
  if (rolesOf(context.team).some((r) => r.id !== except && r.name.toLowerCase() === name.toLowerCase())) {
    invalid('name', 'This team already has a role of this name.')
  }
  const chosen = Array.isArray(context.body.permissions) ? context.body.permissions.map(String) : []
  if (chosen.includes(ownership)) invalid('permissions', 'Transferring ownership belongs to the owner alone.')
  const permissions = completed(chosen)
  if (!covers(context.can, permissions)) invalid('permissions', 'You can give only permissions you have yourself.')
  return { name, description: optional(context.body.description) ?? '', permissions }
}

function ownRole(context: InTeam) {
  const { team, params, can, self } = context
  const role = rolesOf(team).find((r) => r.id === params[1]) ?? refuse(404, 'There is nothing at this address.')
  if (role.shared) refuse(403, 'Every team shares this role, so a team cannot change it.')
  if (membership(team, self.id)!.roleId === role.id) refuse(403, 'You cannot change the role you hold.')
  if (!covers(can, role.permissions)) refuse(403, 'This role can do more than you can, so you cannot change it.')
  return team.roles.find((r) => r.id === role.id)!
}

const emailOf = (value: unknown) => {
  const email = word(value, 'email', 'an email address', 200).toLowerCase()
  if (!/^\S+@\S+\.\S+$/.test(email)) invalid('email', 'Enter a valid email address.')
  return email
}
const account = (db: Database, email: string) => db.users.find((u) => u.email.toLowerCase() === email)

const personal = (team: Team, what: string) => {
  if (team.isPersonal) refuse(409, what)
}
const alone = 'A personal team is for one person. Create a team to work with others.'

function send(invitation: Invitation) {
  invitation.token = newId('invite')
  sent.push({ email: invitation.email, token: invitation.token })
}

/** The invitation a link stands for, if it can still be accepted. */
function offered(db: Database, token: unknown) {
  for (const team of db.teams) {
    const invitation = team.invitations.find((i) => i.token === token)
    if (invitation && standing(invitation) === 'pending' && !team.archivedAt && activeIn(team, invitation.invitedBy)) return { team, invitation }
  }
  return refuse(410, 'This invitation has expired, was withdrawn or was already used. Ask for a new one.', undefined, 'link_expired')
}

function join(db: Database, token: unknown, user: FakeUser) {
  const { team, invitation } = offered(db, token)
  if (user.email.toLowerCase() !== invitation.email) refuse(403, `This invitation was sent to ${invitation.email}. Sign in with that address to accept it.`)
  const existing = membership(team, user.id)
  if (existing) Object.assign(existing, { status: 'active', roleId: invitation.roleId })
  else team.members.push({ id: newId('m'), userId: user.id, roleId: invitation.roleId, status: 'active', joinedAt: now(), addedBy: invitation.invitedBy })
  Object.assign(invitation, { status: 'accepted', respondedAt: now() })
  return team
}

/** An invitation to the person's own address; anyone else is told there is none. */
function own(db: Database, user: FakeUser, id: string) {
  const found = db.teams.flatMap((t) => t.invitations).find((i) => i.id === id && i.email === user.email.toLowerCase())
  return found ?? refuse(404, 'There is nothing at this address.')
}

export function teamRoutes({ proven, signIn, addUser }: Helpers): Route[] {
  return [
    ['GET', '/teams', ({ db, request, me }) => {
      const self = me()
      const mine = db.teams.filter((t) => activeIn(t, self.id)).map((t) => view(db, t, self.id))
      return ok(queryList(mine, request.query ?? {}, {
        text: (t) => `${t.name} ${t.description ?? ''}`,
        filters: { status: (t) => (t.archivedAt ? 'archived' : 'active') },
        sorts: { name: (t) => t.name, createdAt: (t) => t.createdAt },
      }))
    }],
    ['POST', '/teams', ({ db, body, me }) => {
      const self = me('own:teams.team.create')
      const name = word(body.name, 'name', 'a team name')
      const team: Team = {
        id: newId('t'), name, slug: name.toLowerCase().replace(/\W+/g, '-'), description: optional(body.description), isPersonal: false,
        ownerId: self.id, logoUrl: null, archivedAt: null, createdAt: now(), defaultRoleId: null, invitationDays: 7,
        members: [{ id: newId('m'), userId: self.id, roleId: 'team-owner', status: 'active', joinedAt: now(), addedBy: self.id }],
        invitations: [], roles: [],
      }
      db.teams.push(team)
      return ok(detail(db, team, self.id), 201)
    }],
    ['GET', '/teams/:id', inTeam('teams.team.read', ({ db, team, self }) => ok(detail(db, team, self.id)))],
    ['PATCH', '/teams/:id', inTeam('teams.team.update', (context) => {
      const { db, team, self, body } = context
      const name = word(body.name, 'name', 'a team name')
      const days = Number(body.invitationDays)
      if (!Number.isInteger(days) || days < 0 || days > 30) invalid('invitationDays', 'Choose from 1 to 30 days.')
      if (body.defaultRoleId && body.defaultRoleId !== detail(db, team, self.id).defaultRoleId) team.defaultRoleId = assignable(context, body.defaultRoleId)
      Object.assign(team, { name, description: optional(body.description), invitationDays: days || 7 })
      return ok(detail(db, team, self.id))
    })],
    ['DELETE', '/teams/:id', inTeam('teams.team.delete', ({ db, team, self, body }) => {
      proven(db, self, body.currentPassword)
      personal(team, 'A personal team cannot be deleted. It stays as long as your account does.')
      removeTeam(db, team)
      return done
    })],
    ['POST', '/teams/:id/archive', inTeam('teams.team.delete', ({ db, team, self }) => {
      personal(team, 'A personal team cannot be archived. It stays as long as your account does.')
      team.archivedAt = now()
      return ok(detail(db, team, self.id))
    })],
    ['POST', '/teams/:id/restore', inTeam('teams.team.delete', ({ db, team, self }) => {
      team.archivedAt = null
      return ok(detail(db, team, self.id))
    })],
    ['POST', '/teams/:id/switch', inTeam('teams.team.read', ({ db, team, self }) => {
      if (team.archivedAt) refuse(409, 'This team is archived. Restore it to work in it.')
      db.chosen[self.id] = team.id
      // The session as the main server builds it, with this team chosen.
      const role = db.roles.find((r) => r.id === self.roleId)
      return ok({ user: { ...self, roleName: role?.name ?? '—' }, permissions: role?.permissions ?? [], timezone: db.profiles[self.id]?.timezone ?? 'UTC', language: db.profiles[self.id]?.language ?? 'en', support: null, ...sessionTeams(db, self.id) })
    })],
    ['POST', '/teams/:id/ownership', inTeam('teams.ownership.update', ({ db, team, self, body }) => {
      proven(db, self, body.currentPassword)
      if (team.ownerId !== self.id) refuse(403, 'Only the owner can hand the team on.')
      const heir = team.members.find((m) => m.id === body.memberId && m.status === 'active' && m.userId !== self.id)
        ?? invalid('memberId', 'Choose an active member other than yourself.')
      team.ownerId = heir.userId
      heir.roleId = 'team-owner'
      membership(team, self.id)!.roleId = 'team-admin'
      return ok(detail(db, team, self.id))
    })],
    ['POST', '/teams/:id/leave', inTeam('teams.team.read', ({ team, self }) => {
      personal(team, 'A personal team cannot be left. It stays as long as your account does.')
      if (team.ownerId === self.id) refuse(409, 'You own this team. Hand it to someone else, or delete it.')
      membership(team, self.id)!.status = 'removed'
      return done
    })],
    ['POST', '/teams/:id/logo', inTeam('teams.team.update', ({ db, team, self }) => {
      team.logoUrl = '/api/v1/files/logo1'
      return ok(detail(db, team, self.id))
    })],
    ['DELETE', '/teams/:id/logo', inTeam('teams.team.update', ({ db, team, self }) => {
      team.logoUrl = null
      return ok(detail(db, team, self.id))
    })],

    ['GET', '/teams/:id/members', inTeam('members.member.read', (context) => {
      const { team, request } = context
      const query = request.query ?? {}
      const people = [
        ...team.members.map((m) => memberPerson(context, m)),
        ...team.invitations.filter((i) => i.status === 'pending').map((i) => invitedPerson(context, i)),
      ].filter((x) => query.status || x.status !== 'removed')
      return ok(queryList(people, query, {
        text: (x) => `${x.name} ${x.email}`,
        filters: { status: (x) => x.status, roleId: (x) => x.roleId ?? '' },
        sorts: { name: (x) => x.name || x.email, role: (x) => x.roleName, status: (x) => x.status, joinedAt: (x) => x.joinedAt },
      }))
    })],
    ['POST', '/teams/:id/members', inTeam('members.member.create', (context) => {
      const { db, team, self, body } = context
      const email = emailOf(body.email)
      personal(team, alone)
      const roleId = assignable(context, body.roleId)
      const found = account(db, email)
      const existing = found && membership(team, found.id)
      if (existing && existing.status !== 'removed') refuse(409, 'This person is already in the team.')
      const known = found && db.teams.some((t) => activeIn(t, self.id) && activeIn(t, found.id))
      if (!found || found.status !== 'active' || !known) {
        return invalid('email', 'Only people you already share a team with can be added directly. Send an invitation instead.')
      }
      const member: Member = existing ?? { id: newId('m'), userId: found.id, roleId, status: 'active', joinedAt: now(), addedBy: self.id }
      Object.assign(member, { roleId, status: 'active' })
      if (!existing) team.members.push(member)
      return ok(memberPerson(context, member), 201)
    })],
    ['GET', '/teams/:id/members/:member', inTeam('members.member.read', (context) => {
      const member = context.team.members.find((m) => m.id === context.params[1]) ?? refuse(404, 'There is nothing at this address.')
      return ok(memberPerson(context, member))
    })],
    ['PATCH', '/teams/:id/members/:member', inTeam('members.member.update', (context) => {
      const member = managed(context)
      member.roleId = assignable(context, context.body.roleId)
      return ok(memberPerson(context, member))
    })],
    ['POST', '/teams/:id/members/:member/suspend', inTeam('members.member.update', (context) => {
      const member = managed(context)
      member.status = 'suspended'
      return ok(memberPerson(context, member))
    })],
    ['POST', '/teams/:id/members/:member/reactivate', inTeam('members.member.update', (context) => {
      const member = managed(context)
      member.status = 'active'
      return ok(memberPerson(context, member))
    })],
    ['DELETE', '/teams/:id/members/:member', inTeam('members.member.remove', (context) => {
      managed(context).status = 'removed'
      return done
    })],

    ['GET', '/teams/:id/invitations', inTeam('members.member.read', (context) =>
      ok(queryList(context.team.invitations.map((i) => invitationView(context, i)), context.request.query ?? {}, {
        text: (i) => i.email,
        filters: { status: (i) => i.status },
        sorts: { createdAt: (i) => i.createdAt, email: (i) => i.email, expiresAt: (i) => i.expiresAt, status: (i) => i.status },
      })))],
    ['POST', '/teams/:id/invitations', inTeam('members.member.invite', (context) => {
      const { db, team, self, body } = context
      const email = emailOf(body.email)
      personal(team, alone)
      const roleId = assignable(context, body.roleId || 'team-member')
      const found = account(db, email)
      if (found && membership(team, found.id)?.status === 'active') refuse(409, 'This person is already in the team.')
      if (team.invitations.some((i) => i.email === email && standing(i) === 'pending')) refuse(409, 'This address already has an invitation. Send it again instead.')
      const days = Number(body.expiresInDays) || team.invitationDays
      const made: Invitation = {
        id: newId('i'), email, roleId, status: 'pending', invitedBy: self.id, createdAt: now(), lastSentAt: now(), sentCount: 1,
        respondedAt: null, expiresAt: new Date(Date.now() + days * DAY).toISOString(), token: '',
      }
      send(made)
      team.invitations.push(made)
      if (found) {
        tell(db, found.id, {
          category: 'team', event: 'team.invitation_received', link: '/settings/teams', teamId: team.id,
          title: `${self.name} invited you to ${team.name}`, body: 'Accept or decline it under your teams.',
        })
      }
      return ok(invitationView(context, made), 201)
    })],
    ['POST', '/teams/:id/invitations/:invitation/resend', inTeam('members.member.invite', (context) => {
      const invitation = context.team.invitations.find((i) => i.id === context.params[1]) ?? refuse(404, 'There is nothing at this address.')
      if (invitation.status !== 'pending') refuse(409, 'This invitation has been answered or cancelled.')
      send(invitation)
      Object.assign(invitation, {
        sentCount: invitation.sentCount + 1, lastSentAt: now(), invitedBy: context.self.id,
        expiresAt: new Date(Date.now() + context.team.invitationDays * DAY).toISOString(),
      })
      return ok(invitationView(context, invitation))
    })],
    ['DELETE', '/teams/:id/invitations/:invitation', inTeam('members.member.invite', ({ team, params }) => {
      const invitation = team.invitations.find((i) => i.id === params[1]) ?? refuse(404, 'There is nothing at this address.')
      if (invitation.status !== 'pending') refuse(409, 'This invitation has been answered or cancelled.')
      Object.assign(invitation, { status: 'cancelled', respondedAt: now() })
      return done
    })],

    ['GET', '/teams/:id/roles', inTeam('authorization.role.read', (context) =>
      ok({
        items: rolesOf(context.team).map((r) => roleView(context, r)),
        permissions: catalogue.map((x) => ({ ...x, grantable: x.permission !== ownership && context.can.has(x.permission) })),
      }))],
    ['POST', '/teams/:id/roles', inTeam('authorization.role.create', (context) => {
      const made = { id: newId('role'), ...roleInput(context) }
      context.team.roles.push(made)
      return ok(roleView(context, { ...made, shared: false, locked: false }), 201)
    })],
    ['PATCH', '/teams/:id/roles/:role', inTeam('authorization.role.update', (context) => {
      const role = ownRole(context)
      Object.assign(role, roleInput(context, role.id))
      return ok(roleView(context, { ...role, shared: false, locked: false }))
    })],
    ['DELETE', '/teams/:id/roles/:role', inTeam('authorization.role.delete', (context) => {
      const role = ownRole(context)
      const { team } = context
      const used = team.members.some((m) => m.roleId === role.id && m.status !== 'removed')
        || team.invitations.some((i) => i.roleId === role.id && i.status === 'pending')
      if (used) refuse(409, 'Members or invitations still have this role. Give them another first.')
      team.roles = team.roles.filter((r) => r.id !== role.id)
      return done
    })],

    ['GET', '/team-invitations', ({ db, me }) => {
      const self = me()
      return ok({
        items: db.teams.flatMap((team) =>
          team.invitations
            .filter((i) => i.email === self.email.toLowerCase() && standing(i) === 'pending' && !team.archivedAt && activeIn(team, i.invitedBy))
            .map((i) => ({
              id: i.id, teamId: team.id, teamName: team.name, roleName: roleIn(team, i.roleId)?.name ?? '',
              invitedBy: db.users.find((u) => u.id === i.invitedBy)?.name ?? '', expiresAt: i.expiresAt,
            })),
        ),
      })
    }],
    ['POST', '/team-invitations/:id/accept', ({ db, params, me }) => {
      const self = me()
      return ok({ teamId: join(db, own(db, self, params[0]).token, self).id })
    }],
    ['POST', '/team-invitations/:id/reject', ({ db, params, me }) => {
      Object.assign(own(db, me(), params[0]), { status: 'rejected', respondedAt: now() })
      return done
    }],

    ['POST', '/team-invitations/check', ({ db, body }) => {
      const { team, invitation } = offered(db, body.token)
      return ok({
        email: invitation.email, teamId: team.id, teamName: team.name, roleName: roleIn(team, invitation.roleId)?.name ?? '',
        invitedBy: db.users.find((u) => u.id === invitation.invitedBy)?.name ?? '', expiresAt: invitation.expiresAt,
        hasAccount: Boolean(account(db, invitation.email)),
      })
    }],
    ['POST', '/team-invitations/accept', ({ db, body, me }) => ok({ teamId: join(db, body.token, me()).id })],
    ['POST', '/team-invitations/reject', ({ db, body }) => {
      Object.assign(offered(db, body.token).invitation, { status: 'rejected', respondedAt: now() })
      return done
    }],
    ['POST', '/team-invitations/register', ({ db, body, cookie }) => {
      const { invitation } = offered(db, body.token)
      if (!db.settings.allowRegistration) refuse(403, 'Registration is closed. Ask an administrator for an account.', undefined, 'registration_closed')
      if (account(db, invitation.email)) refuse(409, 'You already have an account. Sign in to accept the invitation.')
      if (body.acceptTerms !== true) invalid('acceptTerms', 'Accept the terms and the privacy policy to continue.')
      const name = `${word(body.firstName, 'firstName', 'your first name')} ${String(body.lastName ?? '')}`.trim()
      if (typeof body.password !== 'string' || body.password.length < 8) invalid('password', 'Use at least 8 characters.')
      const made = addUser(db, name, invitation.email, 'viewer', 'active')
      db.passwords[invitation.email] = String(body.password)
      join(db, body.token, made)
      return signIn(db, made, cookie)
    }],
  ]
}
