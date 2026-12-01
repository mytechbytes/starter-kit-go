// What the parts of the stand-in server share.
import type { Received, Sent } from '@/api/transport'

import type { FakeData } from './data'

/** An email the server would have sent. Its link works once, and not for long. */
interface Mail {
  kind: LinkKind
  /** Where it went, when that is not the account's own address. */
  to?: string
  userId: string
  token: string
  expiresAt: number
}
export type LinkKind = 'reset' | 'invite' | 'verify' | 'confirm' | 'recover'

export type FakeUser = FakeData['users'][number]

export interface Database extends FakeData {
  /** Passwords by lower-case email. */
  passwords: Record<string, string>
  mail: Mail[]
  /** The team each signed-in person last chose. */
  chosen: Record<string, string>
  /** What each person turned on or off, as "category channel". */
  choices: Record<string, Record<string, boolean>>
  /** Wording put in place of the built-in one, by "event channel". */
  wording: Record<string, { subject: string; body: string }>
  /** Accounts deleted and not yet erased. */
  deleted: { user: FakeUser; deletedAt: string }[]
  deletedTeams: { team: FakeData['teams'][number]; deletedAt: string }[]
}

export class Refusal {
  constructor(
    readonly status: number,
    readonly message: string,
    readonly fields?: Record<string, string>,
    readonly code?: string,
  ) {}
}
export const refuse = (status: number, message: string, fields?: Record<string, string>, code?: string): never => {
  throw new Refusal(status, message, fields, code)
}
export const invalid = (field: string, message: string) => refuse(422, message, { [field]: message })

export interface Context {
  db: Database
  request: Sent
  /** The parts of the path matched by ":name". */
  params: string[]
  body: Record<string, unknown>
  /** The signed-in user; refuses if there is none, or if they lack the permission. */
  me: (permission?: string) => FakeUser
  /** Sets or, given nothing, clears the sign-in cookie. */
  cookie: (userId?: string) => void
  /** Refuses unless the request carries proof that the person at the keyboard is the account's. */
  proven: () => void
}

export const word = (value: unknown, field: string, label: string, max = 80) => {
  const v = typeof value === 'string' ? value.trim() : ''
  if (!v || v.length > max) invalid(field, `Enter ${label} of at most ${max} characters.`)
  return v
}
export const optional = (value: unknown) => (typeof value === 'string' && value.trim() ? value.trim().slice(0, 80) : null)

export const newId = (prefix: string) => `${prefix}-${Math.random().toString(36).slice(2, 10)}`
export const now = () => new Date().toISOString()

export const ok = (body: unknown, status = 200): Received => ({ status, body })
export const done: Received = { status: 204, body: undefined }

/** As the server rules: only an active account that can do no more than the viewer, and cannot view others itself. */
export function viewable(db: Database, viewer: FakeUser, target: FakeUser) {
  const held = (u: FakeUser) => db.roles.find((r) => r.id === u.roleId)?.permissions ?? []
  const mine = held(viewer)
  const theirs = held(target)
  return mine.includes('platform:users.user.impersonate') && target.id !== viewer.id && target.status === 'active'
    && !theirs.includes('platform:users.user.impersonate') && theirs.every((p) => !p.startsWith('platform:') || mine.includes(p))
}

/** What further kinds of record a search finds, by the key of the answer. */
export const finders: Record<string, (context: Context) => unknown[]> = {}

/** What a part that knows of plans says to the rest. Without it no team is on one and no money is taken. */
export const planning = {
  nameOf: (_db: Database, _teamId: string): string => '',
  ended: (_db: Database, _teamId: string) => {},
  offered: (_db: Database): { id: string; name: string }[] => [],
  money: (_may: boolean): unknown => null,
}

/** How many of something a team has, as a part of the stand-in that knows says: what a plan can limit. */
export const counts: Record<string, (teamId: string) => number> = {}

/** One address of the stand-in server: how it is asked, where, and what answers. */
export type Route = [Context['request']['method'], string, (context: Context) => Received]
