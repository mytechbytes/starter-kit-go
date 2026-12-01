// Short lists of the dashboard: what happened lately, and what leads.
import { ImageIcon, type LucideIcon } from 'lucide-react'

import { Delta } from '@/components/dashboard/delta'
import { Sparkline } from '@/components/dashboard/sparkline'
import { initials } from '@/lib/format'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

const colours = {
  primary: 'bg-chart-1',
  secondary: 'bg-neutral',
  accent: 'bg-success',
  tertiary: 'bg-warning',
}

export interface Happening {
  id: string
  title: string
  detail: string
  ago: string
  icon: LucideIcon
  colour: keyof typeof colours
}

/** A timeline, newest first. */
export function ActivityFeed({ items }: { items: Happening[] }) {
  return (
    <ol className="grid">
      {items.map((item) => (
        <li key={item.id} className="relative flex gap-3 pb-4 last:pb-0 [&:not(:last-child)]:before:absolute [&:not(:last-child)]:before:top-8 [&:not(:last-child)]:before:bottom-0 [&:not(:last-child)]:before:left-4 [&:not(:last-child)]:before:w-px [&:not(:last-child)]:before:bg-border">
          <span className={cn('grid size-8 shrink-0 place-items-center rounded-full text-white', colours[item.colour])}>
            <item.icon className="size-4" aria-hidden />
          </span>
          <div className="grid min-w-0 flex-1">
            <div className="flex items-baseline gap-2">
              <p className="flex-1 truncate font-medium">{item.title}</p>
              <span className="text-xs whitespace-nowrap text-muted-foreground">{item.ago}</span>
            </div>
            <p className="truncate text-xs text-muted-foreground">{item.detail}</p>
          </div>
        </li>
      ))}
    </ol>
  )
}

const pictures = [
  'from-primary to-primary-soft',
  'from-neutral to-secondary',
  'from-success to-success-soft',
  'from-warning to-warning-soft',
]

export interface Leader {
  id: string
  name: string
  /** A second line, such as "246k items". */
  detail?: string
  /** Written at the right, such as "$93,240". */
  value?: string
  /** The change on the period before, where there is one. */
  change?: number
  trend?: number[]
}

/** The first few of a ranking. `pictured` shows a picture placeholder; otherwise the name's initials. */
export function Ranking({ items, pictured }: { items: Leader[]; pictured?: boolean }) {
  return (
    <ol className="grid divide-y">
      {items.map((item, index) => (
        <li key={item.id} className="flex items-center gap-3 py-2.5 first:pt-0 last:pb-0">
          {pictured ? (
            // Replace with the item's own picture.
            <span aria-hidden className={cn('grid h-11 w-16 shrink-0 place-items-center rounded-lg bg-linear-to-br text-white', pictures[index % pictures.length])}>
              <ImageIcon className="size-5" />
            </span>
          ) : (
            <span aria-hidden className="grid size-9 shrink-0 place-items-center rounded-lg bg-secondary text-xs font-bold text-secondary-foreground">
              {initials(item.name)}
            </span>
          )}
          <div className="grid min-w-0 flex-1">
            <p className="truncate font-medium">{item.name}</p>
            {item.detail && <p className="truncate text-xs text-muted-foreground">{item.detail}</p>}
          </div>
          {item.trend && <Sparkline values={item.trend} label={tr('Trend of {name}', { name: item.name })} className="w-14 shrink-0 text-chart-1" />}
          {item.value && <span className="font-semibold tabular-nums">{item.value}</span>}
          {item.change !== undefined && <Delta percent={item.change} className="w-16 justify-end text-xs" />}
        </li>
      ))}
    </ol>
  )
}
