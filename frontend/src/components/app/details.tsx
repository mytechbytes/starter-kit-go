// Showing one record: facts at the side, and titled parts with lists in the middle.
import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

import { initials } from '@/lib/format'
import { tr } from '@/lib/i18n'

export interface Fact {
  icon: LucideIcon
  label: string
  /** A dash is shown for what is not known. */
  value: ReactNode
}

export function Facts({ title, facts }: { title: string; facts: Fact[] }) {
  return (
    <section aria-label={title} className="grid gap-3 border-t pt-5 first:border-t-0 first:pt-0">
      <h2 className="text-base font-semibold">{title}</h2>
      <dl className="grid gap-3">
        {facts.map(({ icon: Icon, label, value }) => (
          <div key={label} className="min-w-0">
            <dt className="flex items-center gap-3 text-muted-foreground">
              <Icon className="size-4 shrink-0 text-neutral" aria-hidden />
              {tr(label)}:
            </dt>
            {/* Indented by the icon and its gap, to start under the label. */}
            <dd className="pl-7 font-medium break-words">{value || '—'}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

export function Part({ title, action, viewAll, children }: {
  title: string
  action?: ReactNode
  /** Where "View all" leads, if only some are shown. */
  viewAll?: string
  children: ReactNode
}) {
  return (
    <section aria-label={title} className="flex min-w-0 flex-col gap-3">
      <div className="flex min-h-8 items-center justify-between gap-3">
        <h2 className="text-lg font-semibold">{title}</h2>
        {action}
      </div>
      {children}
      {viewAll && (
        <Link to={viewAll} className="self-start pt-1 text-sm font-medium text-primary-strong hover:underline" aria-label={tr('View all: {title}', { title })}>{tr('View all')}</Link>
      )}
    </section>
  )
}

export interface Line {
  id: string
  /** Whose initials lead the line; none for a line without a picture. */
  person?: string
  main: ReactNode
  note: ReactNode
}

/** Two-line entries divided by rules. */
export function Lines({ items, empty }: { items: Line[]; empty: string }) {
  if (items.length === 0) return <p className="text-muted-foreground">{empty}</p>
  return (
    <ul className="divide-y border-b">
      {items.map((item) => (
        <li key={item.id} className="flex items-center gap-3 py-3.5">
          {item.person && (
            <span aria-hidden className="grid size-10 shrink-0 place-items-center rounded-full bg-primary-soft text-sm font-semibold text-primary-strong">
              {initials(item.person)}
            </span>
          )}
          <div className="grid min-w-0">
            <p>{item.main}</p>
            <p className="text-muted-foreground">{item.note}</p>
          </div>
        </li>
      ))}
    </ul>
  )
}
