// A stand-in server that runs in the browser, for the demo and the tests. It starts from public/data.json, keeps what is
// changed for this browser tab, and enforces the rules a real server must enforce. It protects nothing: anyone can read
// and change what a browser holds.
import { queryList } from '@/api/mock/query'
import { type DemoData, type Role, type User, demoData } from '@/api/schema'
import type { Received, Sent, Transport } from '@/api/transport'

/** An email the demo would have sent. Its link works once, and not for long. */
interface Mail {
  kind: LinkKind
  userId: string
  token: string
  expiresAt: number
}
export type LinkKind = 'reset' | 'invite'

const HOUR = 3_600_000
const lifetime: Record<LinkKind, number> = { reset: HOUR, invite: 7 * 24 * HOUR }
const addresses: Record<LinkKind, string> = { reset: '/reset-password', invite: '/accept-invitation' }

interface Database extends DemoData {
  /** Passwords by lower-case email. */
  passwords: Record<string, string>
  mail: Mail[]
}

// Raised when the database's shape changes, so that a kept one of the old shape is left behind.
const KEY = 'demo.database.2'
let database: Database | undefined
let source = async (): Promise<unknown> => (await fetch(`${import.meta.env.BASE_URL}data.json`)).json()
const delayMs = import.meta.env.MODE === 'test' ? 0 : 150

/** Starts again from the given data (or from the file). */
export function resetDemo(data?: unknown) {
  database = undefined
  if (data !== undefined) source = async () => structuredClone(data)
  try {
    sessionStorage.removeItem(KEY)
  } catch {
    // nothing was kept
  }
}

async function open(): Promise<Database> {
  if (database) return database
  try {
    const kept = sessionStorage.getItem(KEY)
    if (kept) return (database = JSON.parse(kept) as Database)
  } catch {
    // Start from the file.
  }
  const data = demoData.parse(await source())
  return (database = { ...data, passwords: Object.fromEntries(data.credentials.map((c) => [c.email.toLowerCase(), c.password])), mail: [] })
}

/** The link in the newest email to this address, as an address of the application. Only the demo can know it. */
export async function demoMail(email: string, kind: LinkKind): Promise<string | null> {
  const db = await open()
  const user = db.users.find((u) => u.email.toLowerCase() === email.trim().toLowerCase())
  const mail = db.mail.find((m) => m.userId === user?.id && m.kind === kind && m.expiresAt > Date.now())
  return mail ? `${addresses[kind]}#token=${mail.token}` : null
}

/** "Sends" a link, which replaces any sent before for the same purpose. */
function send(db: Database, userId: string, kind: LinkKind) {
  db.mail = db.mail.filter((m) => !(m.userId === userId && m.kind === kind))
  const bytes = crypto.getRandomValues(new Uint8Array(24))
  const token = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  db.mail.unshift({ kind, userId, token, expiresAt: Date.now() + lifetime[kind] })
}

/** The link's email and person, if the link still works: unused, in time, and the account still as it was. */
function followed(db: Database, value: unknown, kind: LinkKind) {
  const mail = db.mail.find((m) => m.kind === kind && m.token === value && m.expiresAt > Date.now())
  const user = db.users.find((u) => u.id === mail?.userId)
  if (!mail || !user || user.status !== (kind === 'reset' ? 'active' : 'invited')) {
    return refuse(410, 'This link has expired or was already used.')
  }
  return { mail, user }
}

class Refusal {
  constructor(
    readonly status: number,
    readonly message: string,
    readonly fields?: Record<string, string>,
  ) {}
}
const refuse = (status: number, message: string, fields?: Record<string, string>): never => {
  throw new Refusal(status, message, fields)
}
const invalid = (field: string, message: string) => refuse(422, message, { [field]: message })

interface Context {
  db: Database
  request: Sent
  /** The parts of the path matched by ":name". */
  params: string[]
  body: Record<string, unknown>
  /** The signed-in user; refuses if there is none, or if they lack the permission. */
  me: (permission?: string) => User
}

const roleOf = (db: Database, roleId: string) => db.roles.find((r) => r.id === roleId)
const withNames = (db: Database, u: User): User => ({ ...u, roleName: roleOf(db, u.roleId)?.name ?? '—' })
const counted = (db: Database, r: Role): Role => ({ ...r, userCount: db.users.filter((u) => u.roleId === r.id).length })
const permissionsOf = (db: Database, u: User) => roleOf(db, u.roleId)?.permissions ?? []
const sessionOf = (db: Database, u: User) => ({ user: withNames(db, u), permissions: permissionsOf(db, u) })

const word = (value: unknown, field: string, label: string, max = 80) => {
  const v = typeof value === 'string' ? value.trim() : ''
  if (!v || v.length > max) invalid(field, `Enter ${label} of at most ${max} characters.`)
  return v
}
const optional = (value: unknown) => (typeof value === 'string' && value.trim() ? value.trim().slice(0, 80) : null)

function freeEmail(db: Database, value: unknown, except?: string) {
  const email = word(value, 'email', 'an email address', 200)
  if (!/^\S+@\S+\.\S+$/.test(email)) invalid('email', 'Enter a valid email address.')
  if (db.users.some((u) => u.id !== except && u.email.toLowerCase() === email.toLowerCase())) {
    refuse(409, 'This email is already in use.', { email: 'This email is already in use.' })
  }
  return email
}

function goodPassword(value: unknown, field: string) {
  if (typeof value !== 'string' || value.length < 8) invalid(field, 'Use at least 8 characters.')
  return value as string
}

/** Nobody gives away a permission they do not have: otherwise anyone who edits users or roles could take everything. */
function mayAssign(db: Database, me: User, roleId: unknown) {
  const role = roleOf(db, String(roleId)) ?? invalid('roleId', 'Choose a role.')
  const mine = permissionsOf(db, me)
  if (!role.permissions.every((p) => mine.includes(p))) invalid('roleId', 'You cannot give a role with more access than your own.')
  return role.id
}

const newId = (prefix: string) => `${prefix}-${Math.random().toString(36).slice(2, 10)}`
const now = () => new Date().toISOString()

function addUser(db: Database, name: string, email: string, roleId: string, status: User['status']): User {
  const made: User = { id: newId('u'), name, email, roleId, roleName: '', status, jobTitle: null, phone: null, lastActiveAt: null, createdAt: now() }
  db.users.unshift(made)
  return made
}

/** The user's profile, starting empty for those data.json says nothing about. */
const profileOf = (db: Database, userId: string) =>
  (db.profiles[userId] ??= {
    employeeCode: null, address: null, city: null, postcode: null, dateOfBirth: null, startDate: null,
    jobs: [], compensation: [], activity: [], preferences: { emailNotifications: true, weeklySummary: false, securityAlerts: true },
  })

const happened = (db: Database, user: User, action: string) =>
  profileOf(db, user.id).activity.unshift({ id: newId('e'), actor: user.name, action, at: now() })

function fullProfile(db: Database, user: User) {
  const { employeeCode, address, city, postcode, dateOfBirth, startDate } = profileOf(db, user.id)
  return { user: withNames(db, user), employeeCode, address, city, postcode, dateOfBirth, startDate }
}

/** Asked again before what cannot easily be undone. */
function proven(db: Database, user: User, password: unknown) {
  const kept = db.passwords[user.email.toLowerCase()]
  if (kept === undefined || kept !== password) invalid('currentPassword', 'This is not your current password.')
}

/** Someone must always be able to manage access. */
function notTheLast(db: Database, user: User) {
  const locked = (u: User) => roleOf(db, u.roleId)?.locked === true
  if (locked(user) && !db.users.some((u) => u.id !== user.id && u.status === 'active' && locked(u))) {
    refuse(409, 'You are the only administrator. Make someone else one first.')
  }
}

function forget(db: Database, ids: string[]) {
  for (const u of db.users.filter((x) => ids.includes(x.id))) delete db.passwords[u.email.toLowerCase()]
  db.users = db.users.filter((u) => !ids.includes(u.id))
  db.mail = db.mail.filter((m) => !ids.includes(m.userId))
  for (const id of ids) delete db.profiles[id]
}

const isDay = (value: unknown) => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value) && !Number.isNaN(Date.parse(value))

function jobFrom(body: Record<string, unknown>) {
  if (!isDay(body.startDate)) invalid('startDate', 'Enter a date.')
  return {
    department: word(body.department, 'department', 'a department'),
    division: word(body.division, 'division', 'a division'),
    manager: word(body.manager, 'manager', 'a manager'),
    startDate: String(body.startDate),
    location: word(body.location, 'location', 'a location'),
  }
}

const newest = <T>(rows: T[], by: (row: T) => string) => ({ items: [...rows].sort((a, b) => by(b).localeCompare(by(a))) })

const ok = (body: unknown, status = 200): Received => ({ status, body })
const done: Received = { status: 204, body: undefined }

type Route = [Sent['method'], string, (context: Context) => Received]

const routes: Route[] = [
  ['GET', '/auth/config', ({ db }) => ok({ allowRegistration: db.settings.allowRegistration })],
  ['POST', '/auth/login', ({ db, body }) => {
    const email = String(body.email ?? '').trim().toLowerCase()
    const found = db.users.find((u) => u.email.toLowerCase() === email)
    if (!found || db.passwords[email] === undefined || db.passwords[email] !== body.password) return refuse(401, 'Email or password is wrong.')
    if (found.status === 'disabled') return refuse(403, 'This account is disabled.')
    found.lastActiveAt = now()
    happened(db, found, 'signed in')
    return ok({ ...sessionOf(db, found), token: `demo.${found.id}` })
  }],
  ['POST', '/auth/register', ({ db, body }) => {
    if (!db.settings.allowRegistration) refuse(403, 'Registration is closed. Ask an administrator for an account.')
    const name = word(body.name, 'name', 'your name')
    const email = freeEmail(db, body.email)
    const password = goodPassword(body.password, 'password')
    const made = addUser(db, name, email, 'viewer', 'active')
    db.passwords[email.toLowerCase()] = password
    return ok({ ...sessionOf(db, made), token: `demo.${made.id}` }, 201)
  }],
  ['POST', '/auth/logout', () => done],

  ['POST', '/auth/password/forgot', ({ db, body }) => {
    const email = String(body.email ?? '').trim().toLowerCase()
    const found = db.users.find((u) => u.email.toLowerCase() === email)
    // The same answer either way: asking must not show who has an account.
    if (found?.status === 'active') send(db, found.id, 'reset')
    return done
  }],
  ['POST', '/auth/password/check', ({ db, body }) => ok({ email: followed(db, body.token, 'reset').user.email })],
  ['POST', '/auth/password/reset', ({ db, body }) => {
    const { mail, user } = followed(db, body.token, 'reset')
    db.passwords[user.email.toLowerCase()] = goodPassword(body.password, 'password')
    db.mail = db.mail.filter((m) => m !== mail)
    return done
  }],
  ['POST', '/auth/invitations/check', ({ db, body }) => {
    const { user } = followed(db, body.token, 'invite')
    const { email, name, roleName } = withNames(db, user)
    return ok({ email, name, roleName })
  }],
  ['POST', '/auth/invitations/accept', ({ db, body }) => {
    const { mail, user } = followed(db, body.token, 'invite')
    const name = word(body.name, 'name', 'your name')
    db.passwords[user.email.toLowerCase()] = goodPassword(body.password, 'password')
    Object.assign(user, { name, status: 'active', lastActiveAt: now() })
    db.mail = db.mail.filter((m) => m !== mail)
    return ok({ ...sessionOf(db, user), token: `demo.${user.id}` })
  }],
  ['GET', '/auth/me', ({ db, me }) => ok(sessionOf(db, me()))],

  ['GET', '/profile', ({ db, me }) => ok(fullProfile(db, me()))],
  ['PATCH', '/profile', ({ db, body, me }) => {
    const self = me()
    const born = optional(body.dateOfBirth)
    if (born !== null && (!isDay(born) || born > now().slice(0, 10))) invalid('dateOfBirth', 'Enter a date in the past.')
    Object.assign(self, { name: word(body.name, 'name', 'your name'), jobTitle: optional(body.jobTitle), phone: optional(body.phone) })
    Object.assign(profileOf(db, self.id), { address: optional(body.address), city: optional(body.city), postcode: optional(body.postcode), dateOfBirth: born })
    happened(db, self, 'updated this profile')
    return ok(fullProfile(db, self))
  }],
  ['GET', '/profile/jobs', ({ db, me }) => ok(newest(profileOf(db, me().id).jobs, (j) => j.startDate))],
  ['POST', '/profile/jobs', ({ db, body, me }) => {
    const self = me('users.update')
    const made = { id: newId('j'), ...jobFrom(body) }
    profileOf(db, self.id).jobs.push(made)
    happened(db, self, 'added job information')
    return ok(made, 201)
  }],
  ['PATCH', '/profile/jobs/:id', ({ db, params, body, me }) => {
    const self = me('users.update')
    const job = profileOf(db, self.id).jobs.find((j) => j.id === params[0]) ?? refuse(404, 'No such job information.')
    Object.assign(job, jobFrom(body))
    happened(db, self, 'changed job information')
    return ok(job)
  }],
  ['DELETE', '/profile/jobs/:id', ({ db, params, me }) => {
    const self = me('users.update')
    const own = profileOf(db, self.id)
    if (!own.jobs.some((j) => j.id === params[0])) refuse(404, 'No such job information.')
    own.jobs = own.jobs.filter((j) => j.id !== params[0])
    happened(db, self, 'removed job information')
    return done
  }],
  ['GET', '/profile/compensation', ({ db, me }) => ok(newest(profileOf(db, me().id).compensation, (c) => c.effectiveDate))],
  ['GET', '/profile/activity', ({ db, me }) => ok(newest(profileOf(db, me().id).activity, (e) => e.at))],
  ['GET', '/profile/preferences', ({ db, me }) => ok(profileOf(db, me().id).preferences)],
  ['PATCH', '/profile/preferences', ({ db, body, me }) => {
    const own = profileOf(db, me().id)
    own.preferences = {
      emailNotifications: body.emailNotifications === true,
      weeklySummary: body.weeklySummary === true,
      securityAlerts: body.securityAlerts === true,
    }
    return ok(own.preferences)
  }],
  ['POST', '/profile/email', ({ db, body, me }) => {
    const self = me()
    const email = freeEmail(db, body.email, self.id)
    proven(db, self, body.currentPassword)
    const old = self.email.toLowerCase()
    const password = db.passwords[old]
    delete db.passwords[old]
    db.passwords[email.toLowerCase()] = password
    db.mail = db.mail.filter((m) => m.userId !== self.id)
    self.email = email
    happened(db, self, 'changed their email')
    return ok(withNames(db, self))
  }],
  ['POST', '/profile/password', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    db.passwords[self.email.toLowerCase()] = goodPassword(body.newPassword, 'newPassword')
    happened(db, self, 'changed their password')
    return done
  }],
  ['GET', '/profile/export', ({ db, me }) => {
    const self = me()
    const { jobs, compensation, activity, preferences } = profileOf(db, self.id)
    return ok({ ...fullProfile(db, self), jobs, compensation, activity, preferences })
  }],
  ['POST', '/profile/deactivate', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    notTheLast(db, self)
    happened(db, self, 'deactivated their account')
    self.status = 'disabled'
    db.mail = db.mail.filter((m) => m.userId !== self.id)
    return done
  }],
  ['POST', '/profile/delete', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    notTheLast(db, self)
    forget(db, [self.id])
    return done
  }],

  ['GET', '/users', ({ db, request, me }) => {
    me('users.view')
    return ok(queryList(db.users.map((u) => withNames(db, u)), request.query ?? {}, {
      text: (u) => `${u.name} ${u.email}`,
      filters: { role: (u) => u.roleId, status: (u) => u.status },
      sorts: { name: (u) => u.name, roleName: (u) => u.roleName, status: (u) => u.status, lastActiveAt: (u) => u.lastActiveAt, createdAt: (u) => u.createdAt },
    }))
  }],
  ['GET', '/users/:id', ({ db, params, me }) => {
    me('users.view')
    return ok(withNames(db, db.users.find((u) => u.id === params[0]) ?? refuse(404, 'No such user.')))
  }],
  ['POST', '/users', ({ db, body, me }) => {
    const self = me('users.create')
    const name = word(body.name, 'name', 'a name')
    const email = freeEmail(db, body.email)
    const made = addUser(db, name, email, mayAssign(db, self, body.roleId), 'invited')
    send(db, made.id, 'invite')
    return ok(withNames(db, made), 201)
  }],
  ['PATCH', '/users/:id', ({ db, params, body, me }) => {
    const self = me('users.update')
    const target = db.users.find((u) => u.id === params[0]) ?? refuse(404, 'No such user.')
    // Whoever has more access than you is not yours to change.
    if (target.id !== self.id && !permissionsOf(db, target).every((p) => permissionsOf(db, self).includes(p))) {
      refuse(403, 'This user has more access than you.')
    }
    const name = word(body.name, 'name', 'a name')
    const email = freeEmail(db, body.email, target.id)
    if (body.roleId !== target.roleId) {
      if (target.id === self.id) invalid('roleId', 'You cannot change your own role.')
      target.roleId = mayAssign(db, self, body.roleId)
    }
    // Links sent to the old address stop working.
    if (email.toLowerCase() !== target.email.toLowerCase()) {
      const old = target.email.toLowerCase()
      if (db.passwords[old] !== undefined) db.passwords[email.toLowerCase()] = db.passwords[old]
      delete db.passwords[old]
      db.mail = db.mail.filter((m) => m.userId !== target.id)
      if (target.status === 'invited') send(db, target.id, 'invite')
    }
    Object.assign(target, { name, email })
    return ok(withNames(db, target))
  }],
  ['POST', '/users/bulk', ({ db, body, me }) => {
    const action = String(body.action)
    if (!['enable', 'disable', 'delete', 'invite'].includes(action)) refuse(400, 'Unknown action.')
    const self = me(action === 'delete' ? 'users.delete' : 'users.update')
    const ids = Array.isArray(body.ids) ? body.ids.map(String) : []
    // All of them, or none.
    const targets = ids.map((id) => db.users.find((u) => u.id === id) ?? refuse(404, 'No such user.'))
    if (targets.some((u) => u.id === self.id)) refuse(409, 'You cannot do this to your own account.')
    if (targets.some((u) => !permissionsOf(db, u).every((p) => permissionsOf(db, self).includes(p)))) refuse(403, 'One of these users has more access than you.')
    if (action === 'delete') {
      forget(db, ids) // nothing of theirs is left for someone who later takes the same address
    } else if (action === 'invite') {
      if (targets.some((u) => u.status !== 'invited')) refuse(409, 'Only invited users can be sent an invitation.')
      for (const u of targets) send(db, u.id, 'invite')
    } else {
      for (const u of targets) u.status = action === 'enable' ? 'active' : 'disabled'
      if (action === 'disable') db.mail = db.mail.filter((m) => !ids.includes(m.userId))
    }
    return ok({ changed: targets.length })
  }],

  ['GET', '/permissions', ({ db, me }) => {
    me('roles.view')
    return ok({ items: db.permissions })
  }],
  ['GET', '/roles', ({ db, request, me }) => {
    // Choosing a user's role needs the list too.
    const self = me()
    if (!permissionsOf(db, self).some((p) => p === 'roles.view' || p === 'users.view')) refuse(403, 'You do not have permission to do this.')
    return ok(queryList(db.roles.map((r) => counted(db, r)), request.query ?? {}, {
      text: (r) => `${r.name} ${r.description}`,
      sorts: { name: (r) => r.name, userCount: (r) => r.userCount },
    }))
  }],
  ['GET', '/roles/:id', ({ db, params, me }) => {
    me('roles.view')
    return ok(counted(db, roleOf(db, params[0]) ?? refuse(404, 'No such role.')))
  }],
  ['POST', '/roles', ({ db, body, me }) => {
    me('roles.create')
    const name = freeRoleName(db, body.name)
    const made: Role = { id: newId('r'), name, description: optional(body.description) ?? '', system: false, locked: false, permissions: [], userCount: 0 }
    db.roles.push(made)
    return ok(made, 201)
  }],
  ['PATCH', '/roles/:id', ({ db, params, body, me }) => {
    me('roles.update')
    const role = roleOf(db, params[0]) ?? refuse(404, 'No such role.')
    const name = freeRoleName(db, body.name, role.id)
    if (role.system && name !== role.name) invalid('name', 'A built-in role cannot be renamed.')
    Object.assign(role, { name, description: optional(body.description) ?? '' })
    return ok(counted(db, role))
  }],
  ['DELETE', '/roles/:id', ({ db, params, me }) => {
    me('roles.delete')
    const role = roleOf(db, params[0]) ?? refuse(404, 'No such role.')
    if (role.system) refuse(409, 'A built-in role cannot be deleted.')
    if (db.users.some((u) => u.roleId === role.id)) refuse(409, 'Users still have this role. Give them another one first.')
    db.roles = db.roles.filter((r) => r.id !== role.id)
    return done
  }],
  ['PUT', '/roles/:id/permissions', ({ db, params, body, me }) => {
    const self = me('roles.update')
    const role = roleOf(db, params[0]) ?? refuse(404, 'No such role.')
    if (role.locked) refuse(409, `The permissions of ${role.name} cannot be changed.`)
    const wanted = Array.isArray(body.permissions) ? [...new Set(body.permissions.map(String))] : refuse(400, 'Give a list of permissions.')
    if (wanted.some((p) => !db.permissions.some((known) => known.key === p))) refuse(422, 'Unknown permission.')
    const mine = permissionsOf(db, self)
    const changed = [...wanted.filter((p) => !role.permissions.includes(p)), ...role.permissions.filter((p) => !wanted.includes(p))]
    if (changed.some((p) => !mine.includes(p))) refuse(403, 'You can only give or take away permissions you have yourself.')
    role.permissions = db.permissions.map((p) => p.key).filter((p) => wanted.includes(p))
    return ok(counted(db, role))
  }],

  ['GET', '/notifications', ({ db, me }) => {
    me()
    return ok({ items: db.notifications })
  }],
  ['POST', '/notifications/read', ({ db, body, me }) => {
    me()
    const ids = Array.isArray(body.ids) ? body.ids : []
    for (const n of db.notifications) if (ids.includes(n.id)) n.read = true
    return done
  }],

  ['GET', '/settings', ({ db, me }) => {
    me('settings.view')
    return ok(db.settings)
  }],
  ['PATCH', '/settings', ({ db, body, me }) => {
    me('settings.update')
    const next = { ...db.settings, ...body }
    word(next.workspaceName, 'workspaceName', 'a name')
    if (!/^\S+@\S+\.\S+$/.test(String(next.supportEmail))) invalid('supportEmail', 'Enter a valid email address.')
    const minutes = Number(next.sessionTimeoutMinutes)
    if (!Number.isInteger(minutes) || minutes < 5 || minutes > 1440) invalid('sessionTimeoutMinutes', 'Enter 5 to 1440 minutes.')
    db.settings = next as Database['settings']
    return ok(db.settings)
  }],

  ['GET', '/dashboard', ({ db, request, me }) => {
    me('dashboard.view')
    const range = request.query?.range
    return ok(db.dashboard[range === '7d' || range === '90d' ? range : '30d'])
  }],
]

function freeRoleName(db: Database, value: unknown, except?: string) {
  const name = word(value, 'name', 'a name', 40)
  if (db.roles.some((r) => r.id !== except && r.name.toLowerCase() === name.toLowerCase())) invalid('name', 'A role with this name already exists.')
  return name
}

function match(pattern: string, path: string) {
  const found = new RegExp(`^${pattern.replace(/:[a-z]+/g, '([^/]+)')}$`).exec(path)
  return found?.slice(1).map(decodeURIComponent)
}

export const demoServer: Transport = async (request) => {
  await new Promise((resolve) => setTimeout(resolve, delayMs))
  const db = await open()
  // A change that is refused part of the way leaves nothing behind.
  const draft = structuredClone(db)
  try {
    // The fixed paths are listed before those with ":id" that would also match them.
    const route = routes.find(([method, pattern]) => method === request.method && !pattern.includes(':') && pattern === request.path)
      ?? routes.find(([method, pattern]) => method === request.method && match(pattern, request.path))
    if (!route) return { status: 404, body: { error: { message: 'There is nothing at this address.' } } }
    const answer = route[2]({
      db: draft,
      request,
      params: match(route[1], request.path)!,
      body: (request.body ?? {}) as Record<string, unknown>,
      me: (permission) => {
        const user = draft.users.find((u) => `demo.${u.id}` === request.token)
        if (!user || user.status === 'disabled') return refuse(401, 'Please sign in.')
        if (permission && !permissionsOf(draft, user).includes(permission)) return refuse(403, 'You do not have permission to do this.')
        return user
      },
    })
    if (request.method !== 'GET') {
      database = draft
      try {
        sessionStorage.setItem(KEY, JSON.stringify(draft))
      } catch {
        // Kept until the page is reloaded.
      }
    }
    // As over a network: a copy, never the database's own objects.
    return structuredClone(answer)
  } catch (error) {
    if (error instanceof Refusal) return { status: error.status, body: { error: { message: error.message, fields: error.fields } } }
    throw error
  }
}
