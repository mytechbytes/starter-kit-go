import { Suspense } from 'react'
import { Link, Outlet, useRoutes } from 'react-router-dom'

import { allPages } from '@/app.config'
import { AppShell } from '@/components/app/app-shell'
import { ConfirmDialog } from '@/components/app/confirm'
import { PageHeader } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Toaster } from '@/components/ui/toast'
import { TooltipProvider } from '@/components/ui/tooltip'
import { Allowed, Loading, SignedIn, SignedOut, useSessionWatch } from '@/auth/guards'
import { toasts } from '@/lib/toast'
import { publicScreens, screens } from '@/routes'

/** A page of the menu that has no screen yet. */
function Placeholder({ title }: { title: string }) {
  return (
    <>
      <PageHeader title={title} />
      <Empty className="border bg-card py-16">
        <EmptyHeader>
          <EmptyTitle>This page is yours to build</EmptyTitle>
          <EmptyDescription>Add its screen to routes.tsx. The users pages show a list, a form and a dialog.</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <Link to="/profile" className={buttonVariants({ variant: 'outline' })}>Go to your profile</Link>
        </EmptyContent>
      </Empty>
    </>
  )
}

/** Everything behind sign-in shares the menu and top bar, which stay while pages change. */
function Frame() {
  return (
    <SignedIn>
      <AppShell>
        <Suspense fallback={<Loading />}>
          <Outlet />
        </Suspense>
      </AppShell>
    </SignedIn>
  )
}

export default function App() {
  useSessionWatch()
  const page = useRoutes([
    ...publicScreens.map((s) => {
      const screen = <Suspense fallback={<Loading />}>{s.element}</Suspense>
      return { path: s.path, element: s.always ? screen : <SignedOut>{screen}</SignedOut> }
    }),
    {
      element: <Frame />,
      children: [
        ...screens.map((s) => ({ path: s.path, element: <Allowed key={s.path} permission={s.permission}>{s.element}</Allowed> })),
        ...allPages
          .filter((p) => !screens.some((s) => s.path === p.to))
          .map((p) => ({ path: p.to, element: <Allowed permission={p.permission}><Placeholder key={p.to} title={p.label} /></Allowed> })),
        { path: '*', element: <Placeholder title="Page not found" /> },
      ],
    },
  ])
  return (
    <TooltipProvider>
      {page}
      <ConfirmDialog />
      <Toaster manager={toasts} />
    </TooltipProvider>
  )
}
