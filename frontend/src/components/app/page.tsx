import { ArrowLeftIcon, TriangleAlertIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

export function PageHeader({ title, description, back, actions, section = false }: {
  /** Heads a part further down a page that has its own heading. */
  section?: boolean
  title: ReactNode
  description?: ReactNode
  back?: { to: string; label: string }
  actions?: ReactNode
}) {
  const Heading = section ? 'h2' : 'h1'
  return (
    <header className="flex flex-wrap items-end justify-between gap-3">
      <div className="min-w-0 flex-1 basis-64 space-y-1">
        {back && (
          <Link to={back.to} className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
            <ArrowLeftIcon className="size-3.5" aria-hidden />
            {tr(back.label)}
          </Link>
        )}
        <Heading className={cn('font-bold tracking-tight break-words', section ? 'text-xl' : 'text-3xl')}>{title}</Heading>
        {description && <p className="text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  )
}

/** Something went wrong, with a way to try again if there is one. */
export function Problem({ children, retry }: { children: ReactNode; retry?: () => void }) {
  return (
    <div role="alert" className="flex flex-wrap items-center gap-3 rounded-lg bg-destructive/10 p-3 text-sm text-destructive">
      <TriangleAlertIcon className="size-4 shrink-0" aria-hidden />
      <span className="flex-1">{children}</span>
      {retry && <Button variant="outline" size="sm" onClick={retry}>{tr('Try again')}</Button>}
    </div>
  )
}

const tones = {
  good: 'bg-success-soft text-success-strong',
  bad: 'bg-destructive/10 text-destructive',
  warn: 'bg-warning-soft text-warning-strong',
  info: 'bg-primary-soft text-primary-strong',
  plain: 'bg-secondary text-secondary-foreground',
}

export function Status({ tone, children }: { tone: keyof typeof tones; children: ReactNode }) {
  return (
    <Badge variant="secondary" className={cn(tones[tone])}>
      {typeof children === 'string' ? tr(children) : children}
    </Badge>
  )
}
