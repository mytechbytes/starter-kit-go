// Announcements, as the server keeps them.
import { type Context, type Route, done, invalid, newId, now, ok, refuse } from '@/test/fake-api/kit'
import { queryList } from '@/test/fake-api/query'

import type { AdminAnnouncement, AnnouncementDraft } from '../schema'

const kept = { announcements: [] as AdminAnnouncement[], dismissed: new Set<string>() }

export function reset() {
  kept.announcements = []
  kept.dismissed = new Set()
}

const running = (a: AdminAnnouncement) => new Date(a.startsAt) <= new Date() && (!a.endsAt || new Date(a.endsAt) > new Date())

function written(context: Context, draft: AnnouncementDraft, before?: AdminAnnouncement): AdminAnnouncement {
  const startsAt = draft.startsAt ?? before?.startsAt ?? now()
  if (draft.endsAt && new Date(draft.endsAt) <= new Date(startsAt)) invalid('endsAt', 'The end must come after the start.')
  const role = context.db.roles.find((r) => r.id === draft.roleId)
  const texts = Object.fromEntries(Object.entries(draft.texts).filter(([, t]) => t.title || t.body))
  return {
    id: before?.id ?? newId('an'), level: draft.level, roleId: draft.roleId, roleName: role?.name ?? '', startsAt, endsAt: draft.endsAt, texts,
    createdBy: before?.createdBy ?? context.me().name, updatedAt: now(),
  }
}

export const routes: Route[] = [
  ['GET', '/announcements', ({ me }) => {
    const self = me()
    const items = kept.announcements
      .filter((a) => running(a) && (!a.roleId || a.roleId === self.roleId) && !kept.dismissed.has(`${self.id} ${a.id}`))
      .map(({ id, level, startsAt, texts }) => ({ id, level, startsAt, texts }))
    return ok({ items })
  }],
  ['POST', '/announcements/:id/dismiss', ({ me, params }) => {
    kept.dismissed.add(`${me().id} ${params[0]}`)
    return done
  }],
  ['GET', '/admin/announcements', ({ me, request }) => {
    me('platform:announcements.announcement.read')
    return ok(queryList(kept.announcements, request.query ?? {}, { text: (a) => a.texts.en.title, sorts: { startsAt: (a) => a.startsAt } }))
  }],
  ['POST', '/admin/announcements', (context) => {
    context.me('platform:announcements.announcement.update')
    kept.announcements.push(written(context, context.body as unknown as AnnouncementDraft))
    return { status: 201, body: undefined }
  }],
  ['PUT', '/admin/announcements/:id', (context) => {
    context.me('platform:announcements.announcement.update')
    const at = kept.announcements.findIndex((a) => a.id === context.params[0])
    if (at < 0) refuse(404, 'There is nothing at this address.')
    kept.announcements[at] = written(context, context.body as unknown as AnnouncementDraft, kept.announcements[at])
    return done
  }],
  ['DELETE', '/admin/announcements/:id', ({ me, params }) => {
    me('platform:announcements.announcement.update')
    kept.announcements = kept.announcements.filter((a) => a.id !== params[0])
    return done
  }],
]
