// A stand-in for the server, used by the screens' tests only; the application never includes it. It starts from
// data.json and keeps the rules a real server keeps, so that a screen meets real refusals. The server's own tests are in
// the server's folder. Change this with the contract (src/api/schema.ts).
import type { AuthConfig, LoginAttempt, PendingRegistration, ProfileField, ProviderName, SecurityOverview, SessionInfo, User, PasskeyList } from '@/api/schema'
import type { Received, Sent, Transport } from '@/api/transport'

import { adminRoutes } from './admin'
import { fakeData, raw } from './data'
import { featureRoutes, resetFeatures } from './features'
import {
  type Context, type Database, type FakeUser, type LinkKind, Refusal, done, invalid, newId, now, ok, optional, refuse, viewable, word,
} from './kit'
import { installed, moduleRoutes, resetModules } from './modules'
import { notificationRoutes, notify, resetListeners } from './notifications'
import { queryList } from './query'
import { resetSupport, support, supportRoutes } from './support'
import { forgetPerson, ownsWithOthers, resetTeams, sessionTeams, teamRoutes } from './teams'
import { resetTranslations, translationRoutes } from './translations'

export type { LinkKind } from './kit'
export { invitationLink } from './teams'
export { fakeListen } from './notifications'
export { support }
export { wordings } from './translations'

const HOUR = 3_600_000
const lifetime: Record<LinkKind, number> = { reset: HOUR, invite: 7 * 24 * HOUR, verify: 24 * HOUR, confirm: 24 * HOUR, recover: 24 * HOUR }
const addresses: Record<LinkKind, string> = { reset: '/reset-password', invite: '/accept-invitation', verify: '/verify-email', confirm: '/verify-email', recover: '/verify-email' }

interface SecurityState {
  hasPassword: boolean
  pendingEmail: string | null
  twoStep: boolean
  connections: SecurityOverview['connections']
}

let database: Database | undefined
let signedIn: string | undefined

/** What the server offers on the sign-in screens, and what waits to be completed. Tests may change them. */
export const joining = {
  /** Faults the browser reported. */
  faults: [] as Record<string, string>[],
  mobile: true,
  providers: ['google', 'microsoft'] as ProviderName[],
  requiredFields: [] as AuthConfig['requiredFields'],
  registration: null as PendingRegistration | null,
  link: null as { provider: ProviderName; email: string } | null,
  /** The code the last text message, or the authenticator app, shows. */
  code: '123456',
  profileFields: [] as ProfileField[],
  /** Whether a sign-in is recent enough for an account without a password. */
  recent: true,
  /** Whether passkeys can be used, and each account's. */
  passkeys: true,
  keys: { u1: [{ id: 'key-1', name: 'Work laptop', synced: true, createdAt: '2026-11-20T08:00:00Z', lastUsedAt: null }] } as Record<string, PasskeyList['items']>,
  /** The CAPTCHA's public key where one is set up, and whether the server now asks for it besides on joining. */
  captcha: null as { siteKey: string } | null,
  asking: false,
  /** The user whose sign-in waits for its second step. */
  challenge: null as string | null,
  /** How each account is protected, where it differs from a password alone. */
  security: {} as Record<string, Partial<SecurityState>>,
  sessions: [
    { id: 's1', current: true, method: 'password', browser: 'Chrome', os: 'macOS', device: 'Desktop', ip: '198.51.100.7', remember: false, createdAt: '2026-11-28T08:00:00Z', lastActiveAt: '2026-11-28T09:00:00Z' },
    { id: 's2', current: false, method: 'otp', browser: 'Safari', os: 'iOS', device: 'Mobile', ip: '203.0.113.9', remember: true, createdAt: '2026-11-20T08:00:00Z', lastActiveAt: '2026-11-27T09:00:00Z' },
  ] as SessionInfo[],
  logins: Array.from({ length: 14 }, (_, i) => ({
    id: `l${i}`, method: 'password', success: i % 7 !== 3, reason: i % 7 === 3 ? 'wrong_credentials' : '', browser: 'Chrome', os: 'macOS',
    ip: '198.51.100.7', at: new Date(Date.UTC(2026, 10, 28 - i, 9)).toISOString(),
  })) as LoginAttempt[],
}
const unchanged = structuredClone(joining)

/** Starts again from data.json, with nobody signed in. */
export function resetFake() {
  database = undefined
  signedIn = undefined
  Object.assign(joining, structuredClone(unchanged))
  resetTeams()
  resetListeners()
  resetTranslations()
  resetFeatures()
  resetSupport()
  resetModules()
}

/** Gives someone news, as something done elsewhere would. */
export function news(userId: string, title: string) {
  notify(open(), userId, title)
}

/** Stands for the sign-in cookie: whose it is, or nobody's. */
export function actAs(userId: string | undefined) {
  signedIn = userId
  support.view = null
}
export const actingAs = () => signedIn

function open(): Database {
  if (database) return database
  const data = fakeData.parse(structuredClone(raw))
  return (database = { ...data, passwords: Object.fromEntries(data.credentials.map((c) => [c.email.toLowerCase(), c.password])), mail: [], chosen: {}, choices: {}, wording: {}, deleted: [], deletedTeams: [] })
}

/** The link in the newest email to this address, as an address of the application. */
export function mailedLink(email: string, kind: LinkKind): string | null {
  const db = open()
  const user = db.users.find((u) => u.email.toLowerCase() === email.trim().toLowerCase())
  // A recovery link goes to the new address, which no account has yet.
  const mail = db.mail.find((m) => (kind === 'recover' ? m.to?.toLowerCase() === email.trim().toLowerCase() : m.userId === user?.id) && m.kind === kind && m.expiresAt > Date.now())
  return mail ? `${addresses[kind]}#token=${mail.token}` : null
}

/** "Sends" a link, which replaces any sent before for the same purpose. */
function send(db: Database, userId: string, kind: LinkKind, to?: string) {
  db.mail = db.mail.filter((m) => !(m.userId === userId && m.kind === kind))
  const bytes = crypto.getRandomValues(new Uint8Array(24))
  const token = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  db.mail.unshift({ kind, userId, token, to, expiresAt: Date.now() + lifetime[kind] })
}

/** Sends a link to a person, for a test to follow. */
export function addLink(email: string, kind: LinkKind) {
  const db = open()
  send(db, db.users.find((u) => u.email === email)!.id, kind)
  return mailedLink(email, kind)!
}

/** The link's email and person, if the link still works: unused, in time, and the account still as it was. */
function followed(db: Database, value: unknown, kind: LinkKind) {
  const mail = db.mail.find((m) => m.kind === kind && m.token === value && m.expiresAt > Date.now())
  const user = db.users.find((u) => u.id === mail?.userId)
  const wanted = { reset: 'active', invite: 'invited', verify: 'pending', confirm: 'active', recover: 'active' }[kind]
  if (!mail || !user || user.status !== wanted) {
    return refuse(410, 'This link has expired or was already used.')
  }
  return { mail, user }
}

/** Which of the links the verify page follows this is. */
function emailKind(db: Database, token: unknown): LinkKind {
  const kind = db.mail.find((m) => m.token === token)?.kind
  return kind === 'confirm' || kind === 'recover' ? kind : 'verify'
}

const roleOf = (db: Database, roleId: string) => db.roles.find((r) => r.id === roleId)
const withNames = (db: Database, u: FakeUser): FakeUser => ({ ...u, roleName: roleOf(db, u.roleId)?.name ?? '—' })
const permissionsOf = (db: Database, u: FakeUser) => roleOf(db, u.roleId)?.permissions ?? []
const sessionOf = (db: Database, u: FakeUser) => ({
  user: withNames(db, u),
  support: support.view && { byName: db.users.find((v) => v.id === support.view!.viewerId)?.name ?? '', endsAt: support.view.endsAt },
  permissions: permissionsOf(db, u),
  timezone: db.profiles[u.id]?.timezone ?? 'UTC',
  language: db.profiles[u.id]?.language ?? 'en',
  ...sessionTeams(db, u.id),
})

function goodPassword(value: unknown, field: string) {
  if (typeof value !== 'string' || value.length < 8) invalid(field, 'Use at least 8 characters.')
  return value as string
}

function addUser(db: Database, name: string, email: string, roleId: string, status: User['status']): FakeUser {
  const made: FakeUser = {
    id: newId('u'), name, email, emailVerified: status === 'active', roleId, roleName: '', status, jobTitle: null, phone: null, avatarUrl: null,
    lastActiveAt: null, createdAt: now(),
  }
  db.users.unshift(made)
  return made
}

/** The user's profile, starting empty for those data.json says nothing about. */
const profileOf = (db: Database, userId: string) =>
  (db.profiles[userId] ??= {
    firstName: '', lastName: '', company: null, timezone: 'UTC', language: 'en', country: null, customFields: {},
    address: null, city: null, postcode: null, dateOfBirth: null,
    activity: [],
  })

const happened = (db: Database, user: FakeUser, action: string) =>
  profileOf(db, user.id).activity.unshift({ id: newId('e'), actor: user.name, action, at: now() })

function fullProfile(db: Database, user: FakeUser) {
  const { activity: _, ...stored } = profileOf(db, user.id)
  const missing = [!user.avatarUrl && 'Picture', !user.phone && 'Mobile number', !stored.company && 'Company'].filter((m): m is string => !!m)
  return {
    user: withNames(db, user),
    ...stored,
    fields: joining.profileFields,
    completion: { percent: Math.round((100 * (8 - missing.length)) / 8), missing },
  }
}

const securityOf = (userId: string): SecurityState => ({ hasPassword: true, pendingEmail: null, twoStep: false, connections: [], ...joining.security[userId] })
const protect = (userId: string, change: Partial<SecurityState>) => {
  joining.security[userId] = { ...joining.security[userId], ...change }
}
const recovery = ['abcde-fghjk', 'mnpqr-stuvw']

const question = (ceremony: string) => ({ ceremony, options: { publicKey: { challenge: 'Y2hhbGxlbmdl' } } })

/** Where a CAPTCHA is set up, the stand-in takes "person" for an answer. */
function human(token: unknown) {
  if (joining.captcha && token !== 'person') refuse(403, 'Confirm that you are a person, then try again.', undefined, 'captcha_required')
}

/** Asked again before a sensitive change: the password, or a recent sign-in for an account without one. */
function proven(db: Database, user: FakeUser, password: unknown) {
  if (!securityOf(user.id).hasPassword) {
    if (!joining.recent) refuse(403, 'To confirm it is you, sign in again, then try this once more.', undefined, 'reauthentication_required')
    return
  }
  const kept = db.passwords[user.email.toLowerCase()]
  if (kept === undefined || kept !== password) invalid('currentPassword', 'This is not your current password.')
}

function rightCode(value: unknown) {
  if (value !== joining.code) refuse(422, 'That code is wrong.', { code: 'That code is wrong.' }, 'invalid_code')
}

/** Someone must always be able to manage access. */
function notTheLast(db: Database, user: FakeUser) {
  const locked = (u: FakeUser) => roleOf(db, u.roleId)?.locked === true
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

/** Signs a person in, setting the cookie and answering with the session. */
function signIn(db: Database, user: FakeUser, cookie: Context['cookie']) {
  user.lastActiveAt = now()
  happened(db, user, 'signed in')
  cookie(user.id)
  return ok({ status: 'signed_in', session: sessionOf(db, user) })
}

const newest = <T>(rows: T[], by: (row: T) => string) => ({ items: [...rows].sort((a, b) => by(b).localeCompare(by(a))) })

type Route = [Sent['method'], string, (context: Context) => Received]

const routes: Route[] = [
  ['GET', '/auth/config', ({ db }) => ok({
    allowRegistration: db.settings.allowRegistration,
    requiredFields: joining.requiredFields,
    providers: joining.providers,
    mobile: joining.mobile ? { defaultCountry: 'IN', countries: [{ code: 'IN', dialCode: '+91' }, { code: 'US', dialCode: '+1' }] } : null,
    passkeys: joining.passkeys,
    captcha: joining.captcha,
    modules: installed,
  })],
  // A passkey of the stand-in is named after whose it is.
  ['POST', '/auth/passkey/options', () => ok(question('sign-in'))],
  ['POST', '/auth/passkey', ({ db, body, cookie }) => {
    const user = db.users.find((u) => `passkey-of-${u.id}` === (body.credential as { id: string }).id)
    if (!user || !joining.keys[user.id]?.length) return refuse(401, 'That passkey could not be checked. Try again, or sign in another way.')
    return signIn(db, user, cookie)
  }],
  ['POST', '/auth/mfa/passkey/options', () => ok(question('step'))],
  ['POST', '/auth/mfa/passkey', ({ db, body, cookie }) => {
    const user = db.users.find((u) => u.id === joining.challenge) ?? refuse(410, 'This sign-in has expired. Start again from the sign-in page.')
    if ((body.credential as { id: string }).id !== `passkey-of-${user.id}`) return refuse(401, 'That passkey could not be checked. Try again, or sign in another way.')
    joining.challenge = null
    return signIn(db, user, cookie)
  }],
  ['GET', '/security/passkeys', ({ me }) => ok({ available: joining.passkeys, items: joining.keys[me().id] ?? [] })],
  ['POST', '/security/passkeys/options', ({ db, body, me }) => {
    proven(db, me(), body.currentPassword)
    return ok(question('new'))
  }],
  ['POST', '/security/passkeys', ({ body, me }) => {
    const self = me()
    const list = (joining.keys[self.id] ??= [])
    list.push({ id: `key-${list.length + 2}`, name: String(body.name), synced: false, createdAt: new Date().toISOString(), lastUsedAt: null })
    return done
  }],
  ['DELETE', '/security/passkeys/:passkey', ({ db, body, params, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    joining.keys[self.id] = (joining.keys[self.id] ?? []).filter((k) => k.id !== params[0])
    return done
  }],
  ['POST', '/auth/login', ({ db, body, cookie }) => {
    if (joining.asking) human(body.captchaToken)
    const email = String(body.email ?? '').trim().toLowerCase()
    const found = db.users.find((u) => u.email.toLowerCase() === email)
    if (!found || db.passwords[email] === undefined || db.passwords[email] !== body.password) return refuse(401, 'Email or password is wrong.', undefined, 'invalid_credentials')
    if (found.status === 'pending') return refuse(403, 'Confirm your email address first. We sent you a link.', undefined, 'email_unverified')
    if (found.status === 'deactivated') return refuse(403, 'This account is disabled.', undefined, 'account_disabled')
    if (securityOf(found.id).twoStep) {
      joining.challenge = found.id
      return ok({ status: 'mfa_required' })
    }
    return signIn(db, found, cookie)
  }],
  ['POST', '/auth/register', ({ db, body }) => {
    human(body.captchaToken)
    if (!db.settings.allowRegistration) refuse(403, 'Registration is closed. Ask an administrator for an account.')
    if (body.acceptTerms !== true) invalid('acceptTerms', 'Accept the terms and the privacy policy to continue.')
    const name = `${word(body.firstName, 'firstName', 'your first name')} ${String(body.lastName ?? '')}`.trim()
    const email = word(body.email, 'email', 'an email address', 200)
    const password = goodPassword(body.password, 'password')
    // The same answer for an address that is taken.
    if (!db.users.some((u) => u.email.toLowerCase() === email.toLowerCase())) {
      const made = addUser(db, name, email, 'viewer', 'pending')
      db.passwords[email.toLowerCase()] = password
      send(db, made.id, 'verify')
    }
    return ok({ status: 'verification_required' })
  }],
  ['POST', '/auth/email/check', ({ db, body }) => {
    const kind = emailKind(db, body.token)
    const { mail, user } = followed(db, body.token, kind)
    return ok({ email: mail.to ?? user.email, purpose: kind === 'confirm' ? 'add' : kind === 'recover' ? 'recover' : 'register' })
  }],
  ['POST', '/auth/email/verify', ({ db, body, me, cookie }) => {
    const kind = emailKind(db, body.token)
    const { mail, user } = followed(db, body.token, kind)
    if (kind === 'recover') {
      const password = goodPassword(body.password, 'password')
      delete db.passwords[user.email.toLowerCase()]
      Object.assign(user, { email: mail.to!, emailVerified: true })
      db.passwords[user.email.toLowerCase()] = password
      protect(user.id, { twoStep: false, connections: [] })
      db.mail = db.mail.filter((m) => m.userId !== user.id)
      return signIn(db, user, cookie)
    }
    if (kind === 'confirm') {
      if (me().id !== user.id) refuse(403, 'This link is for another account. Sign in to that one and open it again.')
      db.mail = db.mail.filter((m) => m !== mail)
      return ok({ status: 'verified' })
    }
    if (db.passwords[user.email.toLowerCase()] !== body.password) invalid('password', 'That is not the password chosen for this account.')
    user.status = 'active'
    db.mail = db.mail.filter((m) => m !== mail)
    return signIn(db, user, cookie)
  }],
  ['POST', '/auth/verification/resend', ({ db, body }) => {
    const found = db.users.find((u) => u.email.toLowerCase() === String(body.email).toLowerCase())
    if (found?.status === 'pending') send(db, found.id, 'verify')
    return done
  }],
  ['POST', '/auth/otp/request', ({ body }) => {
    const digits = String(body.phone ?? '').replace(/\D/g, '')
    if (digits.length < 10) invalid('phone', 'Enter a valid mobile number.')
    return ok({ phone: `+91${digits.slice(-10)}`, resendAfterSeconds: 60, expiresInSeconds: 300 })
  }],
  ['POST', '/auth/otp/verify', ({ db, body, cookie }) => {
    if (body.code !== joining.code) refuse(422, 'That code is wrong. 4 tries left.', { code: 'That code is wrong. 4 tries left.' }, 'invalid_code')
    const found = db.users.find((u) => u.phone?.replace(/\D/g, '') === String(body.phone).replace(/\D/g, ''))
    if (found) return signIn(db, found, cookie)
    joining.registration = { method: 'otp', email: '', emailLocked: false, phone: String(body.phone), firstName: '', lastName: '', requiredFields: joining.requiredFields }
    return ok({ status: 'registration_required' })
  }],
  ['GET', '/auth/registration', () => ok(joining.registration ?? refuse(410, 'This sign-up has expired. Start again from the sign-in page.'))],
  ['POST', '/auth/registration', ({ db, body, cookie }) => {
    const pending = joining.registration ?? refuse(410, 'This sign-up has expired. Start again from the sign-in page.')
    if (body.acceptTerms !== true) invalid('acceptTerms', 'Accept the terms and the privacy policy to continue.')
    const name = `${word(body.firstName, 'firstName', 'your first name')} ${String(body.lastName ?? '')}`.trim()
    const made = addUser(db, name, pending.emailLocked ? pending.email : `${pending.method}-${db.users.length}@example.com`, 'viewer', 'active')
    made.phone = pending.phone || null
    joining.registration = null
    return signIn(db, made, cookie)
  }],
  ['GET', '/auth/link', () => ok(joining.link ?? refuse(410, 'This step has expired. Start again from the sign-in page.'))],
  ['POST', '/auth/logout-all', ({ me, cookie }) => {
    me()
    cookie()
    return done
  }],
  ['POST', '/auth/logout', ({ cookie }) => {
    cookie()
    return done
  }],

  ['POST', '/auth/password/forgot', ({ db, body }) => {
    const email = String(body.email ?? '').trim().toLowerCase()
    const found = db.users.find((u) => u.email.toLowerCase() === email)
    // The same answer either way: asking must not show who has an account.
    if (found?.status === 'active') send(db, found.id, 'reset')
    return done
  }],
  ['POST', '/auth/password/check', ({ db, body }) => ok({ email: followed(db, body.token, 'reset').user.email })],
  ['POST', '/auth/password/reset', ({ db, body, cookie }) => {
    const { mail, user } = followed(db, body.token, 'reset')
    db.passwords[user.email.toLowerCase()] = goodPassword(body.password, 'password')
    db.mail = db.mail.filter((m) => m !== mail)
    if (signedIn === user.id) cookie() // every session of theirs ends
    return done
  }],
  ['POST', '/auth/invitations/check', ({ db, body }) => {
    const { user } = followed(db, body.token, 'invite')
    const { email, name, roleName } = withNames(db, user)
    return ok({ email, name, roleName })
  }],
  ['POST', '/auth/invitations/accept', ({ db, body, cookie }) => {
    const { mail, user } = followed(db, body.token, 'invite')
    const name = word(body.name, 'name', 'your name')
    const password = goodPassword(body.password, 'password')
    if (body.acceptTerms !== true) invalid('acceptTerms', 'Accept the terms and the privacy policy to continue.')
    db.passwords[user.email.toLowerCase()] = password
    Object.assign(user, { name, status: 'active', emailVerified: true })
    db.mail = db.mail.filter((m) => m !== mail)
    return signIn(db, user, cookie)
  }],
  ['GET', '/auth/me', ({ db, me }) => ok(sessionOf(db, me()))],

  ['GET', '/profile', ({ db, me }) => ok(fullProfile(db, me()))],
  ['PATCH', '/profile', ({ db, body, me }) => {
    const self = me()
    const born = optional(body.dateOfBirth)
    if (born !== null && (!isDay(born) || born > now().slice(0, 10))) invalid('dateOfBirth', 'Enter a date in the past.')
    const custom = (body.customFields ?? {}) as Record<string, string>
    for (const field of joining.profileFields) {
      if (field.required && !custom[field.key]) invalid(`customFields.${field.key}`, 'The server wants this.')
      if (custom[field.key] === 'taken') invalid(`customFields.${field.key}`, 'This number is taken.')
    }
    Object.assign(self, { name: word(body.name, 'name', 'a display name'), jobTitle: optional(body.jobTitle) })
    Object.assign(profileOf(db, self.id), {
      firstName: String(body.firstName ?? ''), lastName: String(body.lastName ?? ''), company: optional(body.company),
      timezone: String(body.timezone), language: String(body.language), country: optional(body.country),
      address: optional(body.address), city: optional(body.city), postcode: optional(body.postcode), dateOfBirth: born, customFields: custom,
    })
    happened(db, self, 'updated this profile')
    return ok(fullProfile(db, self))
  }],
  ['POST', '/profile/avatar', ({ db, me }) => {
    const self = me()
    self.avatarUrl = '/api/v1/files/f1'
    return ok(fullProfile(db, self))
  }],
  ['DELETE', '/profile/avatar', ({ db, me }) => {
    const self = me()
    self.avatarUrl = null
    return ok(fullProfile(db, self))
  }],
  ['GET', '/profile/activity', ({ db, me }) => ok(newest(profileOf(db, me().id).activity, (e) => e.at))],
  ['POST', '/profile/email', ({ db, body, me }) => {
    const self = me()
    const email = word(body.email, 'email', 'an email address', 200)
    proven(db, self, body.currentPassword)
    protect(self.id, { pendingEmail: email })
    return done
  }],
  ['POST', '/profile/email/resend', ({ me }) => {
    me()
    return done
  }],
  ['DELETE', '/profile/email/pending', ({ me }) => {
    protect(me().id, { pendingEmail: null })
    return done
  }],
  ['POST', '/profile/password', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    db.passwords[self.email.toLowerCase()] = goodPassword(body.newPassword, 'newPassword')
    protect(self.id, { hasPassword: true })
    happened(db, self, 'changed their password')
    return done
  }],
  ['POST', '/profile/phone/code', ({ db, body, me }) => {
    proven(db, me(), body.currentPassword)
    const digits = String(body.phone ?? '').replace(/\D/g, '')
    if (digits.length < 10) invalid('phone', 'Enter a valid mobile number.')
    return ok({ phone: `+91${digits.slice(-10)}`, resendAfterSeconds: 60, expiresInSeconds: 300 })
  }],
  ['POST', '/profile/phone/verify', ({ body, me }) => {
    const self = me()
    rightCode(body.code)
    self.phone = String(body.phone)
    return done
  }],
  ['DELETE', '/profile/phone', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    self.phone = null
    return done
  }],
  ['GET', '/security', ({ me }) => {
    const self = me()
    const { hasPassword, pendingEmail, twoStep, connections } = securityOf(self.id)
    return ok({
      hasPassword, email: self.email, emailVerified: self.emailVerified, pendingEmail, phone: self.phone, recentSignIn: joining.recent,
      twoStep: { enabled: twoStep, enabledAt: twoStep ? now() : null, recoveryCodesLeft: twoStep ? recovery.length : 0 },
      connections, providers: joining.providers,
    })
  }],
  ['POST', '/security/mfa/setup', ({ db, body, me }) => {
    proven(db, me(), body.currentPassword)
    return ok({ secret: 'GEZDGNBVGY3TQOJQ', url: 'otpauth://totp/x', qr: 'data:image/png;base64,iVBORw0KGgo=' })
  }],
  ['POST', '/security/mfa/enable', ({ body, me }) => {
    const self = me()
    rightCode(body.code)
    protect(self.id, { twoStep: true })
    return ok({ recoveryCodes: recovery })
  }],
  ['POST', '/security/mfa/disable', ({ db, body, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    rightCode(body.code)
    protect(self.id, { twoStep: false })
    return done
  }],
  ['POST', '/security/mfa/recovery-codes', ({ db, body, me }) => {
    proven(db, me(), body.currentPassword)
    rightCode(body.code)
    return ok({ recoveryCodes: ['new11-codes', 'new22-codes'] })
  }],
  ['POST', '/auth/oauth/:provider/link', ({ db, body, params, me }) => {
    proven(db, me(), body.currentPassword)
    return ok({ url: `https://provider.test/${params[0]}` })
  }],
  ['DELETE', '/security/identities/:provider', ({ db, body, params, me }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    protect(self.id, { connections: securityOf(self.id).connections.filter((c) => c.provider !== params[0]) })
    return done
  }],
  ['GET', '/security/sessions', ({ me }) => {
    me()
    return ok({ items: joining.sessions })
  }],
  ['DELETE', '/security/sessions/:id', ({ params, me }) => {
    me()
    if (!joining.sessions.some((s) => s.id === params[0])) refuse(404, 'There is nothing at this address.')
    joining.sessions = joining.sessions.filter((s) => s.id !== params[0])
    return done
  }],
  ['GET', '/security/logins', ({ request, me }) => {
    me()
    return ok(queryList(joining.logins, request.query ?? {}, {
      text: () => '',
      filters: { status: (a) => (a.success ? 'succeeded' : 'failed') },
      sorts: { at: (a) => a.at },
    }))
  }],
  ['GET', '/security/activity', ({ request, me }) => {
    me()
    const events = [{ id: 'a1', action: 'changed their password', browser: 'Chrome', os: 'macOS', ip: '198.51.100.7', at: '2026-11-27T10:00:00Z' }]
    return ok(queryList(events, request.query ?? {}, { text: () => '', sorts: { at: (e) => e.at } }))
  }],
  ['GET', '/auth/mfa', () =>
    joining.challenge
      ? ok({ passkey: joining.passkeys && (joining.keys[joining.challenge]?.length ?? 0) > 0 })
      : refuse(410, 'This sign-in has expired. Start again from the sign-in page.')],
  ['POST', '/auth/mfa/verify', ({ db, body, cookie }) => {
    const user = db.users.find((u) => u.id === joining.challenge) ?? refuse(410, 'This sign-in has expired. Start again from the sign-in page.')
    rightCode(body.code)
    joining.challenge = null
    return signIn(db, user, cookie)
  }],
  ['GET', '/profile/export', ({ db, me }) => {
    const self = me()
    return ok({ profile: fullProfile(db, self), sessions: joining.sessions, teams: sessionTeams(db, self.id).teams })
  }],
  ['POST', '/profile/deactivate', ({ db, body, me, cookie }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    notTheLast(db, self)
    self.status = 'deactivated'
    cookie()
    return done
  }],
  ['POST', '/profile/delete', ({ db, body, me, cookie }) => {
    const self = me()
    proven(db, self, body.currentPassword)
    notTheLast(db, self)
    const owned = ownsWithOthers(db, self.id)
    if (owned) refuse(409, `You own ${owned}, which others belong to. Hand it to someone else first.`)
    forgetPerson(db, self.id)
    forget(db, [self.id])
    cookie()
    return done
  }],

  ...adminRoutes({ addUser, send, forget, withNames, permissionsOf, securityOf, protect, proven }),
  ...teamRoutes({ proven, signIn, addUser }),
  ...notificationRoutes,
  ...translationRoutes,
  ...featureRoutes,
  ...supportRoutes,
  ...moduleRoutes,
  ['POST', '/admin/users/:id/view', ({ db, params, body, me, cookie }) => {
    const self = me('platform:users.user.impersonate')
    proven(db, self, body.currentPassword)
    const target = db.users.find((u) => u.id === params[0]) ?? refuse(404, 'There is nothing at this address.')
    if (!viewable(db, self, target)) refuse(403, 'This account cannot be viewed.')
    support.view = { viewerId: self.id, endsAt: new Date(Date.now() + 30 * 60_000).toISOString(), reason: String(body.reason) }
    cookie(target.id)
    return done
  }],
  ['POST', '/support/end', ({ cookie }) => {
    if (support.view) cookie(support.view.viewerId)
    support.view = null
    return done
  }],
  ['POST', '/errors', ({ body }) => {
    joining.faults.push(body as Record<string, string>)
    return done
  }],
]

function match(pattern: string, path: string) {
  const found = new RegExp(`^${pattern.replace(/:[a-z]+/g, '([^/]+)')}$`).exec(path)
  return found?.slice(1).map(decodeURIComponent)
}

export const fakeServer: Transport = async (request) => {
  await Promise.resolve()
  const db = open()
  // A change that is refused part of the way leaves nothing behind.
  const draft = structuredClone(db)
  let cookie = signedIn
  try {
    // The fixed paths are listed before those with ":id" that would also match them.
    // While viewing as someone else nothing changes, but for ending it and choosing which team to look at.
    if (support.view && request.method !== 'GET' && !/^\/(support\/end|auth\/(login|logout)|teams\/[^/]+\/switch)$/.test(request.path)) {
      refuse(403, 'You are viewing this account. Nothing can be changed or downloaded.', undefined, 'view_only')
    }
    const route = routes.find(([method, pattern]) => method === request.method && !pattern.includes(':') && pattern === request.path)
      ?? routes.find(([method, pattern]) => method === request.method && match(pattern, request.path))
    if (!route) return { status: 404, body: { error: { message: 'There is nothing at this address.' } } }
    const body = (request.body ?? {}) as Record<string, unknown>
    const me: Context['me'] = (permission) => {
      const user = draft.users.find((u) => u.id === signedIn)
      if (!user || user.status === 'deactivated') return refuse(401, 'Please sign in.')
      if (permission && !permissionsOf(draft, user).includes(permission)) return refuse(403, 'You do not have permission to do this.')
      return user
    }
    const answer = route[2]({
      db: draft,
      request,
      params: match(route[1], request.path)!,
      body,
      me,
      proven: () => proven(draft, me(), body.currentPassword),
      cookie: (userId) => {
        cookie = userId
      },
    })
    if (request.method !== 'GET') database = draft
    signedIn = cookie
    // As over a network: a copy, never the database's own objects.
    return structuredClone(answer)
  } catch (error) {
    if (error instanceof Refusal) return { status: error.status, body: { error: { code: error.code, message: error.message, fields: error.fields } } }
    throw error
  }
}
