// Announcements for this reader, above every page, until each is put away.
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { InfoIcon, TriangleAlertIcon, XIcon } from 'lucide-react'

import { useSession } from '@/auth/session'
import { Band, inReaders } from '@/components/app/banners'
import { Button } from '@/components/ui/button'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'

import { announcementsApi } from './api'

export const announcementsKey = ['announcements']

export function Announcements() {
  const client = useQueryClient()
  const { support } = useSession()
  const { data } = useQuery({ queryKey: [...announcementsKey, 'mine'], queryFn: announcementsApi.mine, refetchInterval: 5 * 60_000 })
  const dismiss = useMutation({
    mutationFn: announcementsApi.dismiss,
    onSettled: () => client.invalidateQueries({ queryKey: announcementsKey }),
    onError: (error) => toast.error(messageOf(error)),
  })
  return data?.map((announcement) => {
    const text = inReaders(announcement.texts)
    if (!text) return null
    const urgent = announcement.level === 'warning'
    return (
      <section key={announcement.id} aria-label={text.title}>
        <Band
          tone={urgent ? 'warning' : 'info'}
          icon={urgent ? <TriangleAlertIcon /> : <InfoIcon />}
          action={
            // Looking as someone else puts nothing of theirs away.
            !support && (
              <Button variant="ghost" size="icon-sm" aria-label={tr('Dismiss {title}', { title: text.title })} disabled={dismiss.isPending} onClick={() => dismiss.mutate(announcement.id)}>
                <XIcon />
              </Button>
            )
          }
        >
          <p className="font-medium">{text.title}</p>
          <p className="whitespace-pre-line text-muted-foreground">{text.body}</p>
        </Band>
      </section>
    )
  })
}
