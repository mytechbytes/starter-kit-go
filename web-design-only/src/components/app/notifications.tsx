import { useQuery, useQueryClient } from '@tanstack/react-query'
import { BellIcon } from 'lucide-react'

import { notificationsApi } from '@/api'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { ago, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'

export function Notifications() {
  const client = useQueryClient()
  const { data: notices = [], error } = useQuery({ queryKey: ['notifications'], queryFn: notificationsApi.all })
  const unread = notices.filter((n) => !n.read)
  const read = async (ids: string[]) => {
    try {
      await notificationsApi.read(ids)
    } catch (failure) {
      toast.error(messageOf(failure))
    }
    await client.invalidateQueries({ queryKey: ['notifications'] })
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-lg" className="relative" aria-label={`Notifications, ${unread.length} unread`} />}>
        <BellIcon className="size-5" />
        {unread.length > 0 && (
          <span aria-hidden className="absolute top-0 right-0 grid h-4.5 min-w-4.5 place-items-center rounded-full bg-destructive px-1 text-[0.65rem] font-semibold text-white">
            {unread.length}
          </span>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-72">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Notifications</DropdownMenuLabel>
          {error && <p className="px-2 py-2 text-destructive">{messageOf(error)}</p>}
          {!error && notices.length === 0 && <p className="px-2 py-2 text-muted-foreground">Nothing new.</p>}
          {notices.map((n) => (
            <DropdownMenuItem key={n.id} className="items-start gap-2 py-2" closeOnClick={false} onClick={() => !n.read && void read([n.id])}>
              <span aria-hidden className={`mt-1.5 size-2 shrink-0 rounded-full ${n.read ? 'bg-transparent' : 'bg-primary'}`} />
              <span className="grid">
                <span className={n.read ? undefined : 'font-medium'}>{n.title}</span>
                <span className="text-xs text-muted-foreground">{ago(n.at)}</span>
              </span>
              {!n.read && <span className="sr-only">Unread</span>}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={unread.length === 0} closeOnClick={false} onClick={() => void read(unread.map((n) => n.id))}>
          Mark all as read
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
