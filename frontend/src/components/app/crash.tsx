// What shows in place of a screen that could not be drawn. Without it the whole page would be left blank.
import { TriangleAlertIcon } from 'lucide-react'
import { Component, type ReactNode } from 'react'

import { Button, buttonVariants } from '@/components/ui/button'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { isMissingPage, reportFault } from '@/lib/faults'
import { tr } from '@/lib/i18n'

/** Loads the application afresh, here or at an address within it. Tests put something else in its place. */
export const page = { reload: () => window.location.reload(), go: (path: string) => window.location.assign(path) }

function Crashed({ error }: { error: unknown }) {
  const missing = isMissingPage(error)
  return (
    <div role="alert">
      <Empty className="border bg-card py-16">
        <EmptyHeader>
          <EmptyMedia variant="icon"><TriangleAlertIcon /></EmptyMedia>
          <EmptyTitle>{missing ? tr('This page could not be loaded') : tr('Something went wrong on this page')}</EmptyTitle>
          <EmptyDescription>
            {missing
              ? tr('Check your connection. The application may also have been updated: reloading fetches the new version.')
              : tr('Reload the page. If it happens again, tell your administrator what you were doing.')}
          </EmptyDescription>
        </EmptyHeader>
        <EmptyContent className="flex-row justify-center">
          <Button onClick={() => page.reload()}>{tr('Reload')}</Button>
          {/* A plain link, which loads the application afresh and needs nothing that may have broken. */}
          <a href="/" className={buttonVariants({ variant: 'outline' })}>{tr('Go to the start')}</a>
        </EmptyContent>
      </Empty>
    </div>
  )
}

/**
 * Catches what goes wrong while the screens inside it are drawn, shows a way on, and reports it. Give it a `key` that
 * changes with the page, so that moving elsewhere tries again. `whole` is for the one around the whole application.
 */
export class CrashBoundary extends Component<{ children: ReactNode; whole?: boolean }, { error: unknown }> {
  state: { error: unknown } = { error: undefined }

  static getDerivedStateFromError(error: unknown) {
    return { error: error ?? new Error('Unknown fault') }
  }

  componentDidCatch(error: unknown) {
    reportFault(error)
  }

  render() {
    if (this.state.error === undefined) return this.props.children
    const shown = <Crashed error={this.state.error} />
    return this.props.whole ? <main className="mx-auto grid min-h-svh w-full max-w-lg content-center p-4">{shown}</main> : shown
  }
}
