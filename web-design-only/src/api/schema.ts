// The contract with the server: the shape of everything sent and received. public/data.json follows it, and every
// answer, demo or real, is checked against it, so a server that differs is noticed at once and by name.
import { z } from '@/lib/zod'

const moment = z.string().min(1) // ISO 8601, such as "2026-11-28T09:30:00Z"

export const permission = z.object({
  key: z.string(), // "<area>.<action>", such as "users.update"
  group: z.string(),
  label: z.string(),
})

export const role = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  /** Built in: cannot be renamed or deleted. */
  system: z.boolean(),
  /** Its permissions cannot be changed, so that someone can always manage access. */
  locked: z.boolean(),
  permissions: z.array(z.string()),
  userCount: z.number(),
})

export const userStatus = z.enum(['active', 'invited', 'disabled'])

export const user = z.object({
  id: z.string(),
  name: z.string(),
  email: z.string(),
  roleId: z.string(),
  roleName: z.string(),
  status: userStatus,
  jobTitle: z.string().nullable(),
  phone: z.string().nullable(),
  lastActiveAt: moment.nullable(),
  createdAt: moment,
})

/** Who is signed in and what they may do. */
export const session = z.object({
  user,
  permissions: z.array(z.string()),
})

/** The answer to signing in or registering. `token` is left out where the server uses a session cookie. */
export const signIn = session.extend({ token: z.string().optional() })

export const authConfig = z.object({ allowRegistration: z.boolean() })

/** Whose password a reset link changes. */
export const resetLink = z.object({ email: z.string() })

/** What an invitation link offers. */
export const invitation = z.object({ email: z.string(), name: z.string(), roleName: z.string() })

export const settings = z.object({
  workspaceName: z.string(),
  supportEmail: z.string(),
  timezone: z.string(),
  language: z.string(),
  allowRegistration: z.boolean(),
  sessionTimeoutMinutes: z.number(),
})

const day = z.string().regex(/^\d{4}-\d{2}-\d{2}$/) // such as "2026-11-28"

/** One's own account, with the personal details that lists of users never carry. */
export const profile = z.object({
  user,
  employeeCode: z.string().nullable(),
  address: z.string().nullable(),
  city: z.string().nullable(),
  postcode: z.string().nullable(),
  dateOfBirth: day.nullable(),
  startDate: day.nullable(),
})

export const jobRecord = z.object({ id: z.string(), department: z.string(), division: z.string(), manager: z.string(), startDate: day, location: z.string() })

export const compensation = z.object({
  id: z.string(),
  amount: z.number(),
  currency: z.string().length(3),
  period: z.enum(['week', 'month', 'quarter', 'year']),
  effectiveDate: day,
})

/** Something that happened to an account, such as who "updated this profile". */
export const activityEntry = z.object({ id: z.string(), actor: z.string(), action: z.string(), at: moment })

export const accountPreferences = z.object({ emailNotifications: z.boolean(), weeklySummary: z.boolean(), securityAlerts: z.boolean() })

/** A profile as data.json keeps it, under the user's id. */
const profileRecord = profile.omit({ user: true }).extend({
  jobs: z.array(jobRecord),
  compensation: z.array(compensation),
  activity: z.array(activityEntry),
  preferences: accountPreferences,
})

export const notification = z.object({ id: z.string(), title: z.string(), at: moment, read: z.boolean() })

const trend = z.array(z.number())

export const dashboard = z.object({
  stats: z.array(
    z.object({
      id: z.string(),
      label: z.string(),
      value: z.number(),
      format: z.enum(['number', 'compact', 'currency']),
      /** Percent against the period before. */
      change: z.number(),
      trend,
      icon: z.string(), // see features/dashboard/icons.ts
      color: z.enum(['primary', 'secondary', 'accent', 'tertiary']),
    }),
  ),
  performance: z.array(z.object({ date: z.string(), current: z.number(), previous: z.number() })),
  ingestion: z.object({
    total: z.number(),
    change: z.number(),
    healthy: z.boolean(),
    days: z.array(z.object({ date: z.string(), value: z.number() })),
  }),
  activity: z.array(z.object({ id: z.string(), type: z.string(), title: z.string(), detail: z.string(), at: moment })),
  collections: z.array(z.object({ id: z.string(), name: z.string(), assets: z.number(), sales: z.number(), change: z.number(), trend })),
  /** At most three parts: add the rest up into one called "Other". */
  licences: z.object({ total: z.number(), parts: z.array(z.object({ name: z.string(), value: z.number() })).max(3) }),
  publishers: z.array(z.object({ id: z.string(), name: z.string(), revenue: z.number(), change: z.number() })),
})

/** One page of a list. */
export const listOf = <T extends z.ZodType>(item: T) =>
  z.object({ items: z.array(item), total: z.number(), page: z.number(), pageSize: z.number() })

export const itemsOf = <T extends z.ZodType>(item: T) => z.object({ items: z.array(item) })

/** The body of every refusal (status 400 and above). `fields` names inputs, each with what is wrong with it. */
export const failure = z.object({
  error: z.object({ message: z.string(), fields: z.record(z.string(), z.string()).optional() }),
})

/** public/data.json, which the demo server starts from. */
export const demoData = z.object({
  credentials: z.array(z.object({ email: z.string(), password: z.string() })),
  permissions: z.array(permission),
  roles: z.array(role),
  users: z.array(user),
  settings,
  profiles: z.record(z.string(), profileRecord),
  notifications: z.array(notification),
  dashboard: z.object({ '7d': dashboard, '30d': dashboard, '90d': dashboard }),
})

export type Permission = z.infer<typeof permission>
export type Role = z.infer<typeof role>
export type User = z.infer<typeof user>
export type UserStatus = z.infer<typeof userStatus>
export type Session = z.infer<typeof session>
export type Settings = z.infer<typeof settings>
export type Profile = z.infer<typeof profile>
export type JobRecord = z.infer<typeof jobRecord>
export type Compensation = z.infer<typeof compensation>
export type ActivityEntry = z.infer<typeof activityEntry>
export type AccountPreferences = z.infer<typeof accountPreferences>
export type Notice = z.infer<typeof notification>
export type DashboardData = z.infer<typeof dashboard>
export type DemoData = z.infer<typeof demoData>
