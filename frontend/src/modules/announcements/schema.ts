// The shapes of what is sent and received about announcements.
import { moment } from '@/api/schema'
import { z } from '@/lib/zod'

const announcementText = z.object({ title: z.string(), body: z.string() })
/** A message from the administrators, as a reader is shown it. */
export const announcement = z.object({
  id: z.string(),
  level: z.enum(['info', 'warning']),
  startsAt: moment,
  /** By language; English is always there. */
  texts: z.record(z.string(), announcementText),
})
export type Announcement = z.infer<typeof announcement>
export const adminAnnouncement = announcement.extend({
  /** The role it is for; none for everyone. */
  roleId: z.string().nullable(),
  roleName: z.string(),
  endsAt: moment.nullable(),
  createdBy: z.string(),
  updatedAt: moment,
})
export type AdminAnnouncement = z.infer<typeof adminAnnouncement>
export interface AnnouncementDraft {
  level: Announcement['level']
  roleId: string | null
  startsAt: string | null
  endsAt: string | null
  texts: Announcement['texts']
}
