// Every request the screens make.
import { z } from '@/lib/zod'

import { request } from '@/api/client'
import { apiUrl } from '@/api/config'
import { at, id, listQuery } from '@/api/query'
import * as s from '@/api/schema'
import type { ListParams } from '@/data/source'

export * from '@/api/schema'
export { listen, setListener } from '@/api/stream'

/** What someone says about themselves when joining. Empty strings for what is not asked. */
export interface Details {
  firstName: string
  lastName: string
  email: string
  company: string
  jobTitle: string
  country: string
  acceptTerms: boolean
}

export const authApi = {
  config: () => request('GET', '/auth/config', s.authConfig),
  me: () => request('GET', '/auth/me', s.session),
  signIn: (body: { email: string; password: string; remember?: boolean; link?: boolean; captchaToken?: string }) =>
    request('POST', '/auth/login', s.authResult, { body }),
  register: (body: Details & { password: string; captchaToken?: string }) => request('POST', '/auth/register', s.authResult, { body }),
  passkeyQuestion: () => request('POST', '/auth/passkey/options', s.passkeyCeremony),
  passkeySignIn: (body: { ceremony: string; credential: unknown; remember?: boolean; link?: boolean }) =>
    request('POST', '/auth/passkey', s.authResult, { body }),
  signOut: () => request('POST', '/auth/logout', null),
  signOutEverywhere: () => request('POST', '/auth/logout-all', null),
}

// A link's token is sent in the body, never in an address, so that it does not end up in server logs.
export const emailApi = {
  check: (linkToken: string) => request('POST', '/auth/email/check', s.emailLink, { body: { token: linkToken } }),
  verify: (body: { token: string; password?: string; remember?: boolean }) =>
    request('POST', '/auth/email/verify', s.authResult, { body }),
  /** Answers the same whether or not a registration is waiting. */
  resend: (email: string, captchaToken?: string) => request('POST', '/auth/verification/resend', null, { body: { email, captchaToken } }),
}

export const passwordApi = {
  /** Answers the same whether or not the address has an account. */
  forgot: (email: string, captchaToken?: string) => request('POST', '/auth/password/forgot', null, { body: { email, captchaToken } }),
  check: (linkToken: string) => request('POST', '/auth/password/check', s.resetLink, { body: { token: linkToken } }),
  reset: (linkToken: string, password: string) => request('POST', '/auth/password/reset', null, { body: { token: linkToken, password } }),
}

export const phoneApi = {
  /** `phone` as it is dialled in `country`, or in international form. */
  requestCode: (body: { phone: string; country: string; captchaToken?: string }) => request('POST', '/auth/otp/request', s.codeSent, { body }),
  verifyCode: (body: { phone: string; code: string; remember?: boolean; link?: boolean }) =>
    request('POST', '/auth/otp/verify', s.authResult, { body }),
}

export const registrationApi = {
  get: () => request('GET', '/auth/registration', s.pendingRegistration),
  complete: (body: Details) => request('POST', '/auth/registration', s.authResult, { body }),
}

export const linkApi = {
  get: () => request('GET', '/auth/link', s.waitingLink),
}

/** The code asked for after the first step, where two-step verification is on. */
export const secondStepApi = {
  /** Refused once there is no sign-in waiting. */
  pending: () => request('GET', '/auth/mfa', s.waitingSecondStep),
  verify: (code: string) => request('POST', '/auth/mfa/verify', s.authResult, { body: { code } }),
  passkeyQuestion: () => request('POST', '/auth/mfa/passkey/options', s.passkeyCeremony),
  passkey: (body: { ceremony: string; credential: unknown }) => request('POST', '/auth/mfa/passkey', s.authResult, { body }),
}

/** The address the browser itself opens to sign in with a provider. */
export function providerStartUrl(provider: s.ProviderName, options: { next?: string; remember?: boolean; link?: boolean } = {}) {
  const query = new URLSearchParams()
  if (options.next && options.next !== '/') query.set('next', options.next)
  if (options.remember) query.set('remember', '1')
  if (options.link) query.set('link', '1')
  return `${apiUrl}/auth/oauth/${provider}/start${query.size ? `?${query}` : ''}`
}

export const invitationApi = {
  check: (linkToken: string) => request('POST', '/auth/invitations/check', s.invitation, { body: { token: linkToken } }),
  accept: (body: { token: string; name: string; password: string; acceptTerms: boolean }) =>
    request('POST', '/auth/invitations/accept', s.authResult, { body }),
}

/** A profile as the form holds it; an empty string clears what may be empty. */
export interface ProfileInput {
  firstName: string
  lastName: string
  name: string
  jobTitle: string
  company: string
  timezone: string
  language: string
  country: string
  address: string
  city: string
  postcode: string
  dateOfBirth: string
  customFields: Record<string, string>
}

/** Proof that the person at the keyboard is the account's; left empty by an account without a password. */
export interface Proof {
  currentPassword?: string
}

/** Everything about one's own account. */
export const profileApi = {
  get: () => request('GET', '/profile', s.profile),
  save: (body: ProfileInput) => request('PATCH', '/profile', s.profile, { body }),
  uploadPicture: (file: File) => {
    const body = new FormData()
    body.set('picture', file)
    return request('POST', '/profile/avatar', s.profile, { body })
  },
  removePicture: () => request('DELETE', '/profile/avatar', s.profile),
  activity: async () => (await request('GET', '/profile/activity', s.itemsOf(s.activityEntry))).items,
  changeEmail: (body: Proof & { email: string }) => request('POST', '/profile/email', null, { body }),
  resendEmailLink: () => request('POST', '/profile/email/resend', null),
  cancelEmailChange: () => request('DELETE', '/profile/email/pending', null),
  changePassword: (body: Proof & { newPassword: string }) => request('POST', '/profile/password', null, { body }),
  requestPhoneCode: (body: Proof & { phone: string; country: string }) => request('POST', '/profile/phone/code', s.codeSent, { body }),
  confirmPhone: (body: { phone: string; code: string }) => request('POST', '/profile/phone/verify', null, { body }),
  removePhone: (body: Proof) => request('DELETE', '/profile/phone', null, { body }),
  export: () => request('GET', '/profile/export', z.record(z.string(), z.unknown())),
  deactivate: (body: Proof) => request('POST', '/profile/deactivate', null, { body }),
  remove: (body: Proof) => request('POST', '/profile/delete', null, { body }),
}

export const passkeysApi = {
  list: () => request('GET', '/security/passkeys', s.passkeyList),
  /** Asks the browser to make one. The server asks who is there first. */
  question: (body: Proof) => request('POST', '/security/passkeys/options', s.passkeyCeremony, { body }),
  add: (body: { ceremony: string; name: string; credential: unknown }) => request('POST', '/security/passkeys', null, { body }),
  remove: (passkeyId: string, body: Proof) => request('DELETE', `/security/passkeys/${id(passkeyId)}`, null, { body }),
}

export const securityApi = {
  overview: () => request('GET', '/security', s.securityOverview),
  sessions: async () => (await request('GET', '/security/sessions', s.itemsOf(s.sessionInfo))).items,
  revokeSession: (sessionId: string) => request('DELETE', `/security/sessions/${id(sessionId)}`, null),
  logins: (params: ListParams) => request('GET', '/security/logins', s.listOf(s.loginAttempt), { query: listQuery(params) }),
  activity: (params: ListParams) => request('GET', '/security/activity', s.listOf(s.securityEvent), { query: listQuery(params) }),
  /** Answers with the provider's address, which the browser is then sent to. */
  connect: (provider: s.ProviderName, body: Proof & { next: string }) =>
    request('POST', `/auth/oauth/${provider}/link`, z.object({ url: z.string() }), { body }),
  disconnect: (provider: s.ProviderName, body: Proof) => request('DELETE', `/security/identities/${provider}`, null, { body }),
  setUpTwoStep: (body: Proof) => request('POST', '/security/mfa/setup', s.enrollment, { body }),
  turnOnTwoStep: (code: string) => request('POST', '/security/mfa/enable', s.recoveryCodes, { body: { code } }),
  turnOffTwoStep: (body: Proof & { code: string }) => request('POST', '/security/mfa/disable', null, { body }),
  newRecoveryCodes: (body: Proof & { code: string }) => request('POST', '/security/mfa/recovery-codes', s.recoveryCodes, { body }),
}

export interface UserInput {
  name: string
  email: string
  /** Empty for the installation's usual role, when adding someone. */
  roleId: string
}

export interface UserChanges extends UserInput {
  firstName: string
  lastName: string
  jobTitle: string
  company: string
}

export type UserAction = 'activate' | 'suspend' | 'deactivate' | 'invite' | 'password-reset' | 'confirmation' | 'sign-out'
export type BulkAction = 'activate' | 'suspend' | 'deactivate' | 'delete' | 'invite'

const aUser = (userId: string, rest = '') => `/admin/users/${id(userId)}${rest}`

/** Accounts, as administrators run them. */
export const usersApi = {
  list: (params: ListParams) => request('GET', '/admin/users', s.listOf(s.user), { query: listQuery(params) }),
  get: (userId: string) => request('GET', aUser(userId), s.userDetail),
  create: (body: UserInput) => request('POST', '/admin/users', s.userDetail, { body }),
  update: (userId: string, body: UserChanges) => request('PATCH', aUser(userId), s.userDetail, { body }),
  remove: (userId: string) => request('DELETE', aUser(userId), null),
  act: (userId: string, action: UserAction) => request('POST', aUser(userId, `/${action}`), null),
  /** For someone locked out. The caller shows again who they are. */
  turnOffSecondStep: (userId: string, body: { currentPassword: string }) => request('POST', aUser(userId, '/two-step-off'), null, { body }),
  /** Starts viewing the application as this person: this browser's requests are then made as them, to read only. */
  view: (userId: string, body: { reason: string; currentPassword: string }) => request('POST', `/admin/users/${id(userId)}/view`, null, { body }),
  recover: (userId: string, body: { email: string; currentPassword: string }) => request('POST', aUser(userId, '/recovery'), null, { body }),
  /** All of them, or none. */
  bulk: (action: BulkAction, ids: string[]) =>
    request('POST', '/admin/users/bulk', z.object({ changed: z.number() }), { body: { action, ids } }),
  teams: async (userId: string) => (await request('GET', aUser(userId, '/teams'), s.itemsOf(s.userTeam))).items,
  sessions: async (userId: string) => (await request('GET', aUser(userId, '/sessions'), s.itemsOf(s.sessionInfo))).items,
  activity: (userId: string, params: ListParams) =>
    request('GET', aUser(userId, '/activity'), s.listOf(s.happening), { query: listQuery(params) }),
}

export interface RoleInput {
  name: string
  description: string
}

const aRole = (roleId: string, rest = '') => `/admin/roles/${id(roleId)}${rest}`

export const rolesApi = {
  list: (params: ListParams) => request('GET', '/admin/roles', s.listOf(s.role), { query: listQuery(params) }),
  /** Every role of a kind, or of both, for choosing one and for the permission mapping. */
  all: async (scope: s.Role['scope'] | '' = '') =>
    (await rolesApi.list({ page: 1, pageSize: 100, sort: 'name', search: '', filters: { scope } })).items,
  get: (roleId: string) => request('GET', aRole(roleId), s.role),
  create: (body: RoleInput & { scope: s.Role['scope'] }) => request('POST', '/admin/roles', s.role, { body }),
  update: (roleId: string, body: RoleInput) => request('PATCH', aRole(roleId), s.role, { body }),
  remove: (roleId: string) => request('DELETE', aRole(roleId), null),
  setPermissions: (roleId: string, permissions: string[]) => request('PUT', aRole(roleId, '/permissions'), s.role, { body: { permissions } }),
  members: (roleId: string, params: ListParams) => request('GET', aRole(roleId, '/members'), s.listOf(s.roleHolder), { query: listQuery(params) }),
}

export const permissionsApi = {
  all: async () => (await request('GET', '/admin/permissions', s.itemsOf(s.permission))).items,
}

const anyTeam = (teamId: string, rest = '') => `/admin/teams/${id(teamId)}${rest}`

/** Every team, as the platform's administrators see it. */
export const allTeamsApi = {
  list: (params: ListParams) => request('GET', '/admin/teams', s.listOf(s.adminTeam), { query: listQuery(params) }),
  get: (teamId: string) => request('GET', anyTeam(teamId), s.adminTeam),
  members: (teamId: string, params: ListParams) => request('GET', anyTeam(teamId, '/members'), s.listOf(s.roleHolder), { query: listQuery(params) }),
  archive: (teamId: string) => request('POST', anyTeam(teamId, '/archive'), s.adminTeam),
  restore: (teamId: string) => request('POST', anyTeam(teamId, '/restore'), s.adminTeam),
  transfer: (teamId: string, memberId: string) => request('POST', anyTeam(teamId, '/owner'), s.adminTeam, { body: { memberId } }),
  remove: (teamId: string) => request('DELETE', anyTeam(teamId), null),
  /** The roles a member may be given. */
  roles: async (teamId: string) => (await request('GET', anyTeam(teamId, '/roles'), s.itemsOf(s.teamRoleChoice))).items,
  addMember: (teamId: string, body: { email: string; roleId: string }) => request('POST', anyTeam(teamId, '/members'), s.adminTeam, { body }),
  removeMember: (teamId: string, memberId: string) => request('DELETE', anyTeam(teamId, `/members/${id(memberId)}`), s.adminTeam),
}

export const deletedUsersApi = {
  list: (params: ListParams) => request('GET', '/admin/deleted-users', s.listOf(s.deletedUser), { query: listQuery(params) }),
  restore: (userId: string) => request('POST', `/admin/deleted-users/${id(userId)}/restore`, null),
  erase: (userId: string, body: { currentPassword: string }) => request('POST', `/admin/deleted-users/${id(userId)}/erase`, null, { body }),
}

export const deletedTeamsApi = {
  list: (params: ListParams) => request('GET', '/admin/deleted-teams', s.listOf(s.deletedTeam), { query: listQuery(params) }),
  restore: (teamId: string) => request('POST', `/admin/deleted-teams/${id(teamId)}/restore`, null),
}

export const supportApi = {
  /** Stops viewing as someone else. */
  end: () => request('POST', '/support/end', null),
}

export const deliveriesApi = {
  list: (params: ListParams) => request('GET', '/admin/deliveries', s.listOf(s.delivery), { query: listQuery(params) }),
}

export const faultsApi = {
  /** Tells the server of a fault in this browser. */
  report: (body: { kind: string; message: string; stack: string; page: string }) => request('POST', '/errors', null, { body }),
}

const aFlag = (key: string) => `/admin/features/${id(key)}`
const allFlags = s.itemsOf(s.featureFlag)

export const featuresApi = {
  /** Which features are on; anyone may ask. */
  states: async () => (await request('GET', '/features', s.featureStates)).features,
  all: async () => (await request('GET', '/admin/features', allFlags)).items,
  add: (body: { key: string; name: string; description: string }) => request('POST', '/admin/features', allFlags, { body }),
  change: (key: string, body: { enabled?: boolean; name?: string; description?: string; audience?: s.FeatureAudience }) =>
    request('PATCH', aFlag(key), allFlags, { body }),
  /** The plans, and the teams whose names hold the words, that a flag can name. */
  targets: (q: string) => request('GET', '/admin/feature-targets', s.featureTargets, { query: q ? { q } : {} }),
  ofTeam: async (teamId: string) => (await request('GET', `/teams/${id(teamId)}/features`, s.featureStates)).features,
  remove: (key: string) => request('DELETE', aFlag(key), allFlags),
}

export const auditApi = {
  list: (params: ListParams) => request('GET', '/admin/audit', s.listOf(s.auditEntry), { query: listQuery(params) }),
  /** The address the browser itself opens to save what a search finds as a file. */
  exportUrl: (search: string, filters: Record<string, string>) => {
    const query = new URLSearchParams(Object.entries({ q: search, ...filters }).filter(([, value]) => value)).toString()
    return `${apiUrl}/admin/audit/export${query ? `?${query}` : ''}`
  },
}

export type NotificationChange = 'read' | 'unread' | 'archive' | 'restore' | 'delete'

const changed = z.object({ changed: z.number() })

/** What one has been told, and what one chooses to receive. */
export const notificationsApi = {
  list: (params: ListParams) => request('GET', '/notifications', s.listOf(s.notification), { query: listQuery(params) }),
  unread: async () => (await request('GET', '/notifications/summary', z.object({ unread: z.number() }))).unread,
  change: (change: NotificationChange, ids: string[]) => request('POST', `/notifications/${change}`, changed, { body: { ids } }),
  readAll: () => request('POST', '/notifications/read-all', changed),
  preferences: () => request('GET', '/notifications/preferences', s.notificationPreferences),
  choose: (changes: { category: string; channel: s.PreferenceChannel; enabled: boolean }[]) =>
    request('PUT', '/notifications/preferences', s.notificationPreferences, { body: { changes } }),
}

type Subscription = { endpoint: string; p256dh: string; auth: string }

export const pushApi = {
  state: () => request('GET', '/notifications/push', s.pushState),
  register: (body: Subscription) => request('POST', '/notifications/push/devices', null, { body }),
  /** Ties a browser already taking this person's notifications to the sign-in in use; any other is left alone. */
  refresh: (body: Subscription) => request('POST', '/notifications/push/refresh', z.object({ registered: z.boolean() }), { body }),
  remove: (deviceId: string) => request('DELETE', `/notifications/push/devices/${id(deviceId)}`, null),
}

/** The wording of messages, for those who may change it. */
export const templatesApi = {
  all: async (language: string) =>
    (await request('GET', '/admin/notification-templates', s.itemsOf(s.messageTemplate), { query: { language } })).items,
  save: (event: string, channel: s.Channel, language: string, body: { subject: string; body: string }) =>
    request('PUT', `/admin/notification-templates/${id(event)}/${channel}`, s.messageTemplate, { query: { language }, body }),
  reset: (event: string, channel: s.Channel, language: string) =>
    request('DELETE', `/admin/notification-templates/${id(event)}/${channel}`, s.messageTemplate, { query: { language } }),
  preview: (event: string, channel: s.Channel, body: { subject: string; body: string }) =>
    request('POST', `/admin/notification-templates/${id(event)}/${channel}/preview`, s.templatePreview, { body }),
}

export const settingsApi = {
  get: () => request('GET', '/admin/settings', s.settings),
  save: (body: s.Settings) => request('PUT', '/admin/settings', s.settings, { body }),
}

export const dashboardApi = {
  get: (range: '7d' | '30d' | '90d') => request('GET', '/admin/dashboard', s.dashboard, { query: { range } }),
}

export interface TeamInput {
  name: string
  description: string
  defaultRoleId: string | null
  invitationDays: number
}

export interface TeamRoleInput {
  name: string
  description: string
  permissions: string[]
}


/** Teams. Each request about one names it, and the server asks that you belong to it. */
export const teamsApi = {
  list: (params: ListParams) => request('GET', '/teams', s.listOf(s.team), { query: listQuery(params) }),
  create: (body: { name: string; description: string }) => request('POST', '/teams', s.teamDetail, { body }),
  get: (teamId: string) => request('GET', at(teamId), s.teamDetail),
  save: (teamId: string, body: TeamInput) => request('PATCH', at(teamId), s.teamDetail, { body }),
  remove: (teamId: string, body: Proof) => request('DELETE', at(teamId), null, { body }),
  archive: (teamId: string) => request('POST', at(teamId, '/archive'), s.teamDetail),
  restore: (teamId: string) => request('POST', at(teamId, '/restore'), s.teamDetail),
  /** Chooses the team to work in. Answers with the session as it now is. */
  switchTo: (teamId: string) => request('POST', at(teamId, '/switch'), s.session),
  transfer: (teamId: string, body: Proof & { memberId: string }) => request('POST', at(teamId, '/ownership'), s.teamDetail, { body }),
  leave: (teamId: string) => request('POST', at(teamId, '/leave'), null),
  uploadLogo: (teamId: string, file: File) => {
    const body = new FormData()
    body.set('picture', file)
    return request('POST', at(teamId, '/logo'), s.teamDetail, { body })
  },
  removeLogo: (teamId: string) => request('DELETE', at(teamId, '/logo'), s.teamDetail),

  members: (teamId: string, params: ListParams) => request('GET', at(teamId, '/members'), s.listOf(s.teamPerson), { query: listQuery(params) }),
  member: (teamId: string, memberId: string) => request('GET', at(teamId, `/members/${id(memberId)}`), s.teamPerson),
  addMember: (teamId: string, body: { email: string; roleId: string }) => request('POST', at(teamId, '/members'), s.teamPerson, { body }),
  changeRole: (teamId: string, memberId: string, roleId: string) =>
    request('PATCH', at(teamId, `/members/${id(memberId)}`), s.teamPerson, { body: { roleId } }),
  suspend: (teamId: string, memberId: string) => request('POST', at(teamId, `/members/${id(memberId)}/suspend`), s.teamPerson),
  reactivate: (teamId: string, memberId: string) => request('POST', at(teamId, `/members/${id(memberId)}/reactivate`), s.teamPerson),
  removeMember: (teamId: string, memberId: string) => request('DELETE', at(teamId, `/members/${id(memberId)}`), null),

  invitations: (teamId: string, params: ListParams) =>
    request('GET', at(teamId, '/invitations'), s.listOf(s.teamInvitation), { query: listQuery(params) }),
  invite: (teamId: string, body: { email: string; roleId: string; expiresInDays: number }) =>
    request('POST', at(teamId, '/invitations'), s.teamInvitation, { body }),
  resend: (teamId: string, invitationId: string) => request('POST', at(teamId, `/invitations/${id(invitationId)}/resend`), s.teamInvitation),
  cancel: (teamId: string, invitationId: string) => request('DELETE', at(teamId, `/invitations/${id(invitationId)}`), null),

  roles: (teamId: string) => request('GET', at(teamId, '/roles'), s.teamRoles),
  createRole: (teamId: string, body: TeamRoleInput) => request('POST', at(teamId, '/roles'), s.teamRole, { body }),
  saveRole: (teamId: string, roleId: string, body: TeamRoleInput) =>
    request('PATCH', at(teamId, `/roles/${id(roleId)}`), s.teamRole, { body }),
  removeRole: (teamId: string, roleId: string) => request('DELETE', at(teamId, `/roles/${id(roleId)}`), null),
}

/** Invitations to one's own address, answered from within the application. */
export const myInvitationsApi = {
  all: async () => (await request('GET', '/team-invitations', s.itemsOf(s.myInvitation))).items,
  accept: (invitationId: string) => request('POST', `/team-invitations/${id(invitationId)}/accept`, z.object({ teamId: z.string() })),
  reject: (invitationId: string) => request('POST', `/team-invitations/${id(invitationId)}/reject`, null),
}

/** A team invitation, seen by whoever holds its link. The token goes in the body, never in an address. */
export const teamLinkApi = {
  check: (linkToken: string) => request('POST', '/team-invitations/check', s.teamOffer, { body: { token: linkToken } }),
  accept: (linkToken: string) => request('POST', '/team-invitations/accept', z.object({ teamId: z.string() }), { body: { token: linkToken } }),
  reject: (linkToken: string) => request('POST', '/team-invitations/reject', null, { body: { token: linkToken } }),
  register: (body: Details & { token: string; password: string }) => request('POST', '/team-invitations/register', s.authResult, { body }),
}

/** The languages on offer and the screens' wording. Open to anyone. */
export const wordingApi = {
  offered: () => request('GET', '/i18n/languages', s.offeredLanguages),
  messages: (language: string) => request('GET', `/i18n/web/${encodeURIComponent(language)}`, s.screenWording),
  /** The language the signed-in person reads in. */
  choose: (language: string) => request('PUT', '/profile/language', null, { body: { language } }),
}

export const translationsApi = {
  languages: () => request('GET', '/admin/i18n/languages', s.itemsOf(s.language)),
  add: (body: { code: string; name: string; nativeName: string }) => request('POST', '/admin/i18n/languages', null, { body }),
  change: (code: string, body: { name: string; nativeName: string; enabled: boolean }) =>
    request('PATCH', `/admin/i18n/languages/${encodeURIComponent(code)}`, null, { body }),
  list: (params: ListParams) => request('GET', '/admin/i18n/translations', s.listOf(s.translation), { query: listQuery(params) }),
  export: (query: Record<string, string>) => request('GET', '/admin/i18n/translations/export', s.screenWording, { query }),
  set: (body: { platform: s.Platform; language: string; key: string; value: string }) =>
    request('PUT', '/admin/i18n/translations', null, { body }),
  reset: (body: { platform: s.Platform; language?: string; key: string }) =>
    request('POST', '/admin/i18n/translations/reset', null, { body }),
  import: (body: { platform: s.Platform; language: string; messages: Record<string, string> }) =>
    request('POST', '/admin/i18n/translations/import', z.object({ imported: z.number() }), { body }),
}
