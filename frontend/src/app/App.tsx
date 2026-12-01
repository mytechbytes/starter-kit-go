import { Suspense } from 'react'
import { Link, Outlet, useRoutes, useLocation } from 'react-router-dom'

import { allPages, app } from '@/app.config'
import { AppShell } from '@/components/app/app-shell'
import { ConfirmDialog } from '@/components/app/confirm'
import { CrashBoundary } from '@/components/app/crash'
import { PageHeader } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { ToastProvider, Toaster } from '@/components/ui/toast'
import { TooltipProvider } from '@/components/ui/tooltip'
import { Allowed, Loading, SignedIn, SignedOut, useSessionWatch } from '@/auth/guards'
import { usePageTitle } from '@/lib/page-title'
import { useTheme } from '@/lib/theme'
import { toasts } from '@/lib/toast'
import { Worded } from '@/features/language/worded'
import { publicScreens, screens } from '@/app/router/routes'
import { tr } from '@/lib/i18n'

/** A page of the menu that has no screen yet. */
function Placeholder({ title }: { title: string }) {
  return (
    <>
      <PageHeader title={title} />
      <Empty className="border bg-card py-16">
        <EmptyHeader>
          <EmptyTitle>{tr('This page is yours to build')}</EmptyTitle>
          <EmptyDescription>{tr('Add its screen to routes.tsx. The users pages show a list, a form and a dialog.')}</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <Link to="/profile" className={buttonVariants({ variant: 'outline' })}>{tr('Go to your profile')}</Link>
        </EmptyContent>
      </Empty>
    </>
  )
}

/** Everything behind sign-in shares the menu and top bar, which stay while pages change, and if one fails. */
function Frame() {
  const { pathname } = useLocation()
  return (
    <SignedIn>
      <AppShell>
        <CrashBoundary key={pathname}>
          <Suspense fallback={<Loading />}>
            <Outlet />
          </Suspense>
        </CrashBoundary>
      </AppShell>
    </SignedIn>
  )
}

export default function App() {
  useSessionWatch()
  useTheme()
  usePageTitle(app.name)
  const page = useRoutes([
    ...publicScreens.map((s) => {
      const screen = (
        <CrashBoundary key={s.path} whole>
          <Suspense fallback={<Loading />}>{s.element}</Suspense>
        </CrashBoundary>
      )
      return { path: s.path, element: s.always ? screen : <SignedOut>{screen}</SignedOut> }
    }),
    {
      element: <Frame />,
      children: [
        ...screens.map((s) => ({ path: s.path, element: <Allowed key={s.path} permission={s.permission} feature={s.feature} module={s.module}>{s.element}</Allowed> })),
        ...allPages()
          .filter((p) => !screens.some((s) => s.path === p.to))
          .map((p) => ({ path: p.to, element: <Allowed permission={p.permission}><Placeholder key={p.to} title={p.label} /></Allowed> })),
        { path: '*', element: <Placeholder title={tr('Page not found')} /> },
      ],
    },
  ])
  return (
    // The messages are held outside, so that one such as "saved" stays when the screens are made anew in other words.
    <ToastProvider manager={toasts}>
      <Worded>
        <TooltipProvider>
          {page}
          <ConfirmDialog />
          <Toaster />
        </TooltipProvider>
      </Worded>
    </ToastProvider>
  )
}
