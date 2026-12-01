// The shapes of what is sent and received about maintenance mode.
import { moment } from '@/api/schema'
import { z } from '@/lib/zod'

/** The notice while changes are refused. Nothing is told while it is off. */
export const maintenance = z.object({
  enabled: z.boolean(),
  /** What to say, by language; empty for the application's own words. */
  messages: z.record(z.string(), z.string()),
  /** Only told to people: nothing switches itself off. */
  expectedEnd: moment.nullable(),
})
export type Maintenance = z.infer<typeof maintenance>
export const maintenanceSwitch = maintenance.extend({ startedAt: moment.nullable(), updatedAt: moment.nullable(), updatedBy: z.string() })
export type MaintenanceSwitch = z.infer<typeof maintenanceSwitch>
