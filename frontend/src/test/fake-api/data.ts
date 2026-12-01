// The shape of data.json, which the fake server starts from.
import * as s from '@/api/schema'
import { z } from '@/lib/zod'

import raw from './data.json'

/** A profile as data.json keeps it, under the user's id. */
const profileRecord = s.profile
  .omit({ user: true, fields: true, completion: true })
  .extend({ activity: z.array(s.activityEntry) })

const moment = z.string()

/** A team as data.json keeps it, with who belongs to it and who has been asked. */
const teamRecord = s.team.pick({ id: true, name: true, slug: true, description: true, isPersonal: true, logoUrl: true, archivedAt: true, createdAt: true }).extend({
  ownerId: z.string(),
  defaultRoleId: z.string().nullable(),
  invitationDays: z.number(),
  members: z.array(z.object({
    id: z.string(), userId: z.string(), roleId: z.string(), status: z.enum(['active', 'suspended', 'removed']), joinedAt: moment, addedBy: z.string(),
  })),
  invitations: z.array(z.object({
    id: z.string(), email: z.string(), roleId: z.string(), status: z.enum(['pending', 'accepted', 'rejected', 'cancelled']), invitedBy: z.string(),
    createdAt: moment, expiresAt: moment, lastSentAt: moment, sentCount: z.number(), respondedAt: moment.nullable(),
    /** What the emailed link carries. A real server keeps only its hash. */
    token: z.string(),
  })),
  /** The team's own roles. */
  roles: z.array(z.object({ id: z.string(), name: z.string(), description: z.string(), permissions: z.array(z.string()) })),
})

/** What data.json holds of billing: billing's part of the stand-in says what shape it has. */
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export interface BillingData {}

export const fakeData = z.object({
  credentials: z.array(z.object({ email: z.string(), password: z.string() })),
  permissions: z.array(s.permission),
  roles: z.array(s.role),
  // Everyone here signs in by email and has a role, though a real account may lack either.
  users: z.array(s.user.extend({ email: z.string(), roleId: z.string() })),
  settings: s.settings,
  teams: z.array(teamRecord),
  profiles: z.record(z.string(), profileRecord),
  notifications: z.array(s.notification.extend({ userId: z.string() })),
  /** Read by billing's part of the stand-in, which knows its shapes. */
  billing: z.custom<BillingData>(),
})

export type FakeData = z.infer<typeof fakeData>
export { raw }
