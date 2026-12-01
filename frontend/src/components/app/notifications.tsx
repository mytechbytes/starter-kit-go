// The bell: how much is unread, the newest, and the way to all of it.
import { useQuery } from '@tanstack/react-query'
import { BellIcon } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { notificationsApi } from '@/api'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { noticeKey, useFollow, useLiveNotifications, useNoticesChanged, useUnread } from '@/features/notifications/model'
import { ago, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

const SHOWN = 6

export function Notifications() {
  useLiveNotifications()
  const navigate = useNavigate()
  const changed = useNoticesChanged()
  const follow = useFollow()
  const [open, setOpen] = useState(false)
  const unread = useUnread().data ?? 0
  const { data, error } = useQuery({
    queryKey: [noticeKey, 'newest'],
    queryFn: () => notificationsApi.list({ page: 1, pageSize: SHOWN, sort: '-createdAt', search: '', filters: {} }),
    enabled: open,
  })
  const readAll = async () => {
    try {
      await notificationsApi.readAll()
    } catch (failure) {
      toast.error(messageOf(failure))
    }
    await changed()
  }
  return (
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-lg" className="relative" aria-label={tr('Notifications, {unread} unread', { unread })} />}>
        <BellIcon className="size-5" />
        {unread > 0 && (
          <span aria-hidden className="absolute top-0 right-0 grid h-4.5 min-w-4.5 place-items-center rounded-full bg-destructive px-1 text-[0.65rem] font-semibold text-destructive-foreground">
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{tr('Notifications')}</DropdownMenuLabel>
          {error && <p className="px-2 py-2 text-destructive">{messageOf(error)}</p>}
          {data?.items.length === 0 && <p className="px-2 py-2 text-muted-foreground">{tr('Nothing yet.')}</p>}
          {data?.items.map((n) => (
            <DropdownMenuItem key={n.id} className="items-start gap-2 py-2" onClick={() => void follow(n)}>
              <span aria-hidden className={`mt-1.5 size-2 shrink-0 rounded-full ${n.read ? 'bg-transparent' : 'bg-primary'}`} />
              <span className="grid min-w-0">
                <span className={n.read ? 'break-words' : 'font-medium break-words'}>{n.title}</span>
                <span className="line-clamp-2 text-xs text-muted-foreground">{n.body}</span>
                <span className="text-xs text-muted-foreground">{ago(n.createdAt)}</span>
              </span>
              {!n.read && <span className="sr-only">{tr('Unread')}</span>}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={unread === 0} closeOnClick={false} onClick={() => void readAll()}>{tr('Mark all as read')}</DropdownMenuItem>
        <DropdownMenuItem onClick={() => navigate('/notifications')}>{tr('View all notifications')}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
