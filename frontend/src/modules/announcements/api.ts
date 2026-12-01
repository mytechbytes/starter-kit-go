// The requests about announcements.
import { request } from '@/api/client'
import { id, listQuery } from '@/api/query'
import { itemsOf, listOf } from '@/api/schema'
import type { ListParams } from '@/data/source'

import * as s from './schema'

export * from './schema'

const anAnnouncement = (announcementId: string) => `/admin/announcements/${id(announcementId)}`

export const announcementsApi = {
  /** Those to show the person signed in. */
  mine: async () => (await request('GET', '/announcements', itemsOf(s.announcement))).items,
  dismiss: (announcementId: string) => request('POST', `/announcements/${id(announcementId)}/dismiss`, null),
  list: (params: ListParams) => request('GET', '/admin/announcements', listOf(s.adminAnnouncement), { query: listQuery(params) }),
  publish: (body: s.AnnouncementDraft) => request('POST', '/admin/announcements', null, { body }),
  change: (announcementId: string, body: s.AnnouncementDraft) => request('PUT', anAnnouncement(announcementId), null, { body }),
  remove: (announcementId: string) => request('DELETE', anAnnouncement(announcementId), null),
}
