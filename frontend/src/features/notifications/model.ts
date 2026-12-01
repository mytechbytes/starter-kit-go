// What the screens of notifications share: counting the unread, hearing of new ones, and following one.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useRef } from 'react'
import { useNavigate } from 'react-router-dom'

import { type Notice, listen, notificationsApi } from '@/api'
import { sessionKey } from '@/auth/session'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg } from '@/lib/i18n'
import { named, once } from '@/core/modules'

/** The first word of every cached notification query, the lists included. */
export const noticeKey = 'notifications'
export const invitationsKey = ['my-invitations']

/** How often to look anyway, should the live connection be unable to say. */
const LOOK_EVERY_MS = 60_000

export const useUnread = () =>
  useQuery({ queryKey: [noticeKey, 'unread'], queryFn: notificationsApi.unread, refetchInterval: LOOK_EVERY_MS })

/** Reads everything about notifications again. */
export function useNoticesChanged() {
  const client = useQueryClient()
  return useCallback(
    () => client.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith(noticeKey) }),
    [client],
  )
}

/**
 * Keeps the screen current while someone is signed in. Placed once. News can be that one's place in a team changed, so
 * when there is more unread than before, the session and the teams are read again too.
 */
export function useLiveNotifications() {
  const client = useQueryClient()
  const changed = useNoticesChanged()
  useEffect(() => listen(() => void changed()), [changed])

  const { data: unread } = useUnread()
  const before = useRef<number>(undefined)
  useEffect(() => {
    if (unread === undefined) return
    if (before.current !== undefined && unread > before.current) {
      void client.invalidateQueries({ queryKey: sessionKey })
      void client.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('team') })
      void client.invalidateQueries({ queryKey: invitationsKey })
    }
    before.current = unread
  }, [unread, client])
}

/** Opens where a notification leads, marking it read. */
export function useFollow() {
  const navigate = useNavigate()
  const changed = useNoticesChanged()
  return async (notice: Notice) => {
    if (notice.link) navigate(notice.link)
    if (notice.read) return
    try {
      await notificationsApi.change('read', [notice.id])
    } catch (error) {
      toast.error(messageOf(error))
    }
    await changed()
  }
}

export const categoryNames = once((): Record<string, string> => ({
  account: msg('Account'),
  security: msg('Security'),
  team: msg('Teams'),
  ...named('notificationCategories'),
  administration: msg('Administration'),
}))

export const channelNames = { in_app: msg('In the application'), email: msg('Email'), sms: msg('Text message'), push: msg('Browser') } as const
