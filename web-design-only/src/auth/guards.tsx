// What stands between an address and its screen.
import { useQueryClient } from '@tanstack/react-query'
import { ShieldAlertIcon } from 'lucide-react'
import { type ReactNode, useEffect } from 'react'
import { Link, Navigate, useLocation, useSearchParams } from 'react-router-dom'

import { whenSignedOut } from '@/api/client'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { Spinner } from '@/components/ui/spinner'
import { SessionContext, farewellKey, safeNext, sessionKey, useCan, useSessionQuery } from '@/auth/session'
import { messageOf } from '@/lib/format'

export const Loading = () => (
  <div role="status" aria-label="Loading" className="grid place-items-center py-24">
    <Spinner className="size-6" />
  </div>
)

/** Notices, from any request, that the session has ended. Placed once, around everything. */
export function useSessionWatch() {
  const client = useQueryClient()
  useEffect(() => {
    // Only the answer is changed: asking again here would be answered the same way, for ever.
    whenSignedOut(() => client.setQueryData(sessionKey, null))
  }, [client])
}

function useKnownSession(render: (session: NonNullable<ReturnType<typeof useSessionQuery>['data']> | null) => ReactNode) {
  const { data, error, refetch } = useSessionQuery()
  if (data !== undefined) return render(data)
  if (error) return <main className="mx-auto max-w-md p-6"><Problem retry={() => void refetch()}>{messageOf(error)}</Problem></main>
  return <Loading />
}

export function SignedIn({ children }: { children: ReactNode }) {
  const { pathname, search } = useLocation()
  const client = useQueryClient()
  return useKnownSession((session) => {
    if (!session) {
      // Someone who left on purpose is not brought back to where they were.
      const next = client.getQueryData(farewellKey) ? '/' : pathname + search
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
        <EmptyTitle>You cannot open this page</EmptyTitle>
        <EmptyDescription>Your role does not include it. Ask an administrator if you need it.</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Link to="/profile" className={buttonVariants({ variant: 'outline' })}>Go to your profile</Link>
      </EmptyContent>
    </Empty>
  )
}

export function Allowed({ permission, children }: { permission?: string; children: ReactNode }) {
  const can = useCan()
  return can(permission) ? children : <Forbidden />
}
