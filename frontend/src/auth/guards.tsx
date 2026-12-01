// What stands between an address and its screen.
import { useQueryClient } from '@tanstack/react-query'
import { PowerOffIcon, ShieldAlertIcon } from 'lucide-react'
import { type ReactNode, useEffect } from 'react'
import { Link, Navigate, useLocation, useSearchParams } from 'react-router-dom'

import { whenSignedOut, whenViewEnded } from '@/api/client'
import { useFeatureCheck, useFeatures } from '@/auth/features'
import { useModuleCheck } from '@/core/modules'
import { page } from '@/components/app/crash'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Spinner } from '@/components/ui/spinner'
import { SessionContext, farewellKey, safeNext, sessionKey, useCan, useSessionQuery } from '@/auth/session'
import { messageOf, showTimesIn } from '@/lib/format'
import { tr } from '@/lib/i18n'

export const Loading = () => (
  <div role="status" aria-label={tr('Loading')} className="grid place-items-center py-24">
    <Spinner className="size-6" />
  </div>
)

/** Notices, from any request, that the session has ended. Placed once, around everything. */
export function useSessionWatch() {
  const client = useQueryClient()
  useEffect(() => {
    // Only the answer is changed: asking again here would be answered the same way, for ever.
    whenSignedOut(() => client.setQueryData(sessionKey, null))
    // What is on screen is someone else's: the application starts afresh, as whoever was looking.
    whenViewEnded(() => page.reload())
  }, [client])
}

function useKnownSession(render: (session: NonNullable<ReturnType<typeof useSessionQuery>['data']> | null) => ReactNode) {
  const { data, error, refetch } = useSessionQuery()
  if (data !== undefined) {
    // Before the screens below read it.
    showTimesIn(data?.timezone)
    return render(data)
  }
  if (error) return <main className="mx-auto max-w-md p-6"><Problem retry={() => void refetch()}>{messageOf(error)}</Problem></main>
  return <Loading />
}

export function SignedIn({ children }: { children: ReactNode }) {
  const { pathname, search } = useLocation()
  const client = useQueryClient()
  return useKnownSession((session) => {
    if (!session) {
      // Someone who left on purpose is not brought back to where they were.
      const next = client.getQueryData(farewellKey) !== undefined ? '/' : pathname + search
      return <Navigate to={next === '/' ? '/sign-in' : `/sign-in?next=${encodeURIComponent(next)}`} replace />
    }
    return <SessionContext value={session}>{children}</SessionContext>
  })
}

/** Sign-in and registration: someone already signed in goes straight on. */
export function SignedOut({ children }: { children: ReactNode }) {
  const [address] = useSearchParams()
  return useKnownSession((session) => (session ? <Navigate to={safeNext(address.get('next'))} replace /> : children))
}

export function Forbidden() {
  return (
    <Empty className="border bg-card py-16">
      <EmptyHeader>
        <EmptyMedia variant="icon"><ShieldAlertIcon /></EmptyMedia>
        <EmptyTitle>{tr('You cannot open this page')}</EmptyTitle>
        <EmptyDescription>{tr('Your role does not include it. Ask an administrator if you need it.')}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Link to="/profile" className={buttonVariants({ variant: 'outline' })}>{tr('Go to your profile')}</Link>
      </EmptyContent>
    </Empty>
  )
}

export function SwitchedOff() {
  return (
    <Empty className="border bg-card py-16">
      <EmptyHeader>
        <EmptyMedia variant="icon"><PowerOffIcon /></EmptyMedia>
        <EmptyTitle>{tr('This feature is switched off')}</EmptyTitle>
        <EmptyDescription>{tr('An administrator has switched it off for everyone.')}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Link to="/profile" className={buttonVariants({ variant: 'outline' })}>{tr('Go to your profile')}</Link>
      </EmptyContent>
    </Empty>
  )
}

/** A page, for those who may open it, while its feature is on. */
export function Allowed({ permission, feature, module, children }: { permission?: string; feature?: string; module?: string; children: ReactNode }) {
  const can = useCan()
  const on = useFeatureCheck()
  const { isPending } = useFeatures()
  const installed = useModuleCheck()
  if (!can(permission)) return <Forbidden />
  if ((feature !== undefined && isPending) || (module !== undefined && installed.isPending)) return <Loading />
  // A part the server does not have is as unavailable as one switched off.
  return on(feature) && installed.has(module) ? children : <SwitchedOff />
}
