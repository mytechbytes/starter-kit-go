// What is said above every page.
import { useMutation } from '@tanstack/react-query'
import { EyeIcon } from 'lucide-react'
import { type ReactNode, useEffect } from 'react'

import { supportApi } from '@/api'
import { useSession } from '@/auth/session'
import { page } from '@/components/app/crash'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { messageOf, timeOf } from '@/lib/format'
import { currentLanguage, tr } from '@/lib/i18n'
import { toast } from '@/lib/toast'
import { cn } from '@/lib/utils'


/** The wording in the reader's language, or in English. */
export function inReaders<T>(texts: Record<string, T>): T | undefined {
  return texts[currentLanguage()] ?? texts.en
}

const tones = {
  info: 'border-primary/30 bg-primary-soft/60',
  warning: 'border-warning/50 bg-warning-soft',
  strong: 'border-destructive/50 bg-destructive/10',
}

export function Band({ tone, icon, children, action }: { tone: keyof typeof tones; icon: ReactNode; children: ReactNode; action?: ReactNode }) {
  return (
    <div className={cn('flex flex-wrap items-start gap-3 rounded-lg border px-4 py-3 text-sm', tones[tone])}>
      <span className="mt-0.5 shrink-0 [&>svg]:size-4" aria-hidden>{icon}</span>
      <div className="min-w-0 flex-1 basis-48 break-words">{children}</div>
      {action}
    </div>
  )
}

/** Always there while someone looks as another person, with the way back. */
export function SupportNotice() {
  const { support, user } = useSession()
  const end = useMutation({
    mutationFn: supportApi.end,
    // Everything on screen is the other person's: the application starts afresh.
    onSuccess: () => page.go(`/users/${user.id}`),
    onError: (error) => toast.error(messageOf(error)),
  })
  const until = support?.endsAt
  useEffect(() => {
    if (!until) return
    const timer = window.setTimeout(() => page.reload(), Math.max(0, new Date(until).getTime() - Date.now()) + 1000)
    return () => window.clearTimeout(timer)
  }, [until])
  if (!support) return null
  return (
    // Stays in sight below the top bar however far the page is scrolled.
    <div role="status" className="sticky top-18 z-10 rounded-lg bg-background">
      <Band
        tone="strong"
        icon={<EyeIcon />}
        action={
          <Button size="sm" disabled={end.isPending} onClick={() => end.mutate()}>
            {end.isPending && <Spinner />}
            {tr('Stop viewing')}
          </Button>
        }
      >
        <p className="font-medium">{tr('You are viewing as {name}. Nothing can be changed.', { name: user.name })}</p>
        <p className="text-muted-foreground">{tr('This ends at {time}.', { time: timeOf(support.endsAt) })}</p>
      </Band>
    </div>
  )
}
