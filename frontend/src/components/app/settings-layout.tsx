// Settings: the sections down the side, and in each a row for every setting.
import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

import { Card } from '@/components/ui/card'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

export interface SettingsSection {
  id: string
  label: string
  /** Set apart at the end, in the warning colour. */
  danger?: boolean
}

export function SettingsLayout({ sections, current, to, children }: {
  sections: SettingsSection[]
  current: string
  to: (id: string) => string
  children: ReactNode
}) {
  return (
    <Card className="py-0">
      <div className="grid md:grid-cols-[14rem_minmax(0,1fr)]">
        <nav aria-label={tr('Settings sections')} className="flex gap-1 overflow-x-auto border-b p-3 md:flex-col md:gap-2 md:border-r md:border-b-0 md:p-6">
          {sections.map((section) => (
            <Link
              key={section.id}
              to={to(section.id)}
              aria-current={section.id === current ? 'page' : undefined}
              className={cn(
                'rounded-full px-4 py-2 text-sm font-medium whitespace-nowrap md:self-start',
                section.danger
                  ? 'text-destructive hover:bg-destructive/10 aria-[current=page]:bg-destructive/10 md:mt-6'
                  : 'text-muted-foreground hover:bg-muted hover:text-foreground aria-[current=page]:bg-primary-soft aria-[current=page]:text-primary-strong',
              )}
            >
              {tr(section.label)}
            </Link>
          ))}
        </nav>
        <div className="min-w-0 p-4 md:min-h-[32rem] md:p-8">{children}</div>
      </div>
    </Card>
  )
}

export function SettingsPanel({ title, note, tag, plain, children }: {
  title: string
  note?: ReactNode
  tag?: ReactNode
  /** The content is not rows, so no rules are drawn between and under it. */
  plain?: boolean
  children: ReactNode
}) {
  return (
    <section aria-label={title} className="grid gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h2 className="text-lg font-semibold">{title}</h2>
        {tag}
      </div>
      {note && <p className="text-muted-foreground">{note}</p>}
      <div className={plain ? 'pt-3' : 'divide-y border-b'}>{children}</div>
    </section>
  )
}

/** What it is on the left; its value and the way to change it on the right. */
export function SettingRow({ title, description, value, tag, children }: {
  title: string
  description: ReactNode
  value?: ReactNode
  /** A word beside the title, such as that the row is not yet connected. */
  tag?: ReactNode
  children?: ReactNode
}) {
  return (
    <div role="group" aria-label={title} className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 py-5">
      <div className="grid min-w-0 flex-1 basis-64 gap-1">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-[0.95rem] font-medium">{title}</h3>
          {tag}
        </div>
        <p className="text-muted-foreground">{description}</p>
      </div>
      {(value !== undefined || children) && (
        <div className="flex min-w-0 items-center gap-4">
          {value !== undefined && <span className="min-w-0 text-right break-words">{value || '—'}</span>}
          {children}
        </div>
      )}
    </div>
  )
}
