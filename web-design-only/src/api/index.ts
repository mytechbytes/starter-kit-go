// Every request the screens make. docs/API.md describes the same list for whoever builds the server.
import { z } from '@/lib/zod'

import { request, token } from '@/api/client'
import * as s from '@/api/schema'
import type { ListParams } from '@/data/source'

export * from '@/api/schema'

const id = encodeURIComponent

function listQuery({ page, pageSize, sort, search, filters }: ListParams) {
  const query: Record<string, string> = { page: String(page), pageSize: String(pageSize), sort }
  if (search) query.q = search
  for (const [name, value] of Object.entries(filters)) if (value) query[name] = value
  return query
}

async function enter(path: '/auth/login' | '/auth/register' | '/auth/invitations/accept', body: object) {
  const answer = await request('POST', path, s.signIn, { body })
  token.set(answer.token)
  return answer
}

export const authApi = {
  config: () => request('GET', '/auth/config', s.authConfig),
  me: () => request('GET', '/auth/me', s.session),
  signIn: (body: { email: string; password: string }) => enter('/auth/login', body),
  register: (body: { name: string; email: string; password: string }) => enter('/auth/register', body),
  async signOut() {
    try {
      await request('POST', '/auth/logout', null)
    } finally {
      token.set(undefined)
    }
  },
}

// A link's token is sent in the body, never in an address, so that it does not end up in server logs.
export const passwordApi = {
  /** Answers the same whether or not the address has an account. */
  forgot: (email: string) => request('POST', '/auth/password/forgot', null, { body: { email } }),
  check: (linkToken: string) => request('POST', '/auth/password/check', s.resetLink, { body: { token: linkToken } }),
  reset: (linkToken: string, password: string) => request('POST', '/auth/password/reset', null, { body: { token: linkToken, password } }),
}

export const invitationApi = {
  check: (linkToken: string) => request('POST', '/auth/invitations/check', s.invitation, { body: { token: linkToken } }),
  accept: (body: { token: string; name: string; password: string }) => enter('/auth/invitations/accept', body),
}

export type ProfileInput = Pick<s.User, 'name' | 'jobTitle' | 'phone'> & Pick<s.Profile, 'address' | 'city' | 'postcode' | 'dateOfBirth'>
export type JobInput = Omit<s.JobRecord, 'id'>

/** Everything about one's own account. */
export const profileApi = {
  get: () => request('GET', '/profile', s.profile),
  save: (body: ProfileInput) => request('PATCH', '/profile', s.profile, { body }),
  jobs: async () => (await request('GET', '/profile/jobs', s.itemsOf(s.jobRecord))).items,
  addJob: (body: JobInput) => request('POST', '/profile/jobs', s.jobRecord, { body }),
  saveJob: (jobId: string, body: JobInput) => request('PATCH', `/profile/jobs/${id(jobId)}`, s.jobRecord, { body }),
  removeJob: (jobId: string) => request('DELETE', `/profile/jobs/${id(jobId)}`, null),
  compensation: async () => (await request('GET', '/profile/compensation', s.itemsOf(s.compensation))).items,
  activity: async () => (await request('GET', '/profile/activity', s.itemsOf(s.activityEntry))).items,
  preferences: () => request('GET', '/profile/preferences', s.accountPreferences),
  savePreferences: (body: s.AccountPreferences) => request('PATCH', '/profile/preferences', s.accountPreferences, { body }),
  changeEmail: (body: { email: string; currentPassword: string }) => request('POST', '/profile/email', s.user, { body }),
  changePassword: (body: { currentPassword: string; newPassword: string }) => request('POST', '/profile/password', null, { body }),
  export: () => request('GET', '/profile/export', z.record(z.string(), z.unknown())),
  deactivate: (currentPassword: string) => request('POST', '/profile/deactivate', null, { body: { currentPassword } }),
  remove: (currentPassword: string) => request('POST', '/profile/delete', null, { body: { currentPassword } }),
}

export interface UserInput {
  name: string
  email: string
  roleId: string
}

export const usersApi = {
  list: (params: ListParams) => request('GET', '/users', s.listOf(s.user), { query: listQuery(params) }),
  get: (userId: string) => request('GET', `/users/${id(userId)}`, s.user),
  create: (body: UserInput) => request('POST', '/users', s.user, { body }),
  update: (userId: string, body: UserInput) => request('PATCH', `/users/${id(userId)}`, s.user, { body }),
  bulk: (action: 'enable' | 'disable' | 'delete' | 'invite', ids: string[]) =>
    request('POST', '/users/bulk', z.object({ changed: z.number() }), { body: { action, ids } }),
}

export interface RoleInput {
  name: string
  description: string
}

export const rolesApi = {
  list: (params: ListParams) => request('GET', '/roles', s.listOf(s.role), { query: listQuery(params) }),
  /** Every role, for choosing one and for the permission mapping. */
  all: async () => (await rolesApi.list({ page: 1, pageSize: 100, sort: 'name', search: '', filters: {} })).items,
  get: (roleId: string) => request('GET', `/roles/${id(roleId)}`, s.role),
  create: (body: RoleInput) => request('POST', '/roles', s.role, { body }),
  update: (roleId: string, body: RoleInput) => request('PATCH', `/roles/${id(roleId)}`, s.role, { body }),
  remove: (roleId: string) => request('DELETE', `/roles/${id(roleId)}`, null),
  setPermissions: (roleId: string, permissions: string[]) =>
    request('PUT', `/roles/${id(roleId)}/permissions`, s.role, { body: { permissions } }),
}

export const permissionsApi = {
  all: async () => (await request('GET', '/permissions', s.itemsOf(s.permission))).items,
}

export const notificationsApi = {
  all: async () => (await request('GET', '/notifications', s.itemsOf(s.notification))).items,
  read: (ids: string[]) => request('POST', '/notifications/read', null, { body: { ids } }),
}

export const settingsApi = {
  get: () => request('GET', '/settings', s.settings),
  save: (body: s.Settings) => request('PATCH', '/settings', s.settings, { body }),
}

export const dashboardApi = {
  get: (range: '7d' | '30d' | '90d') => request('GET', '/dashboard', s.dashboard, { query: { range } }),
}
