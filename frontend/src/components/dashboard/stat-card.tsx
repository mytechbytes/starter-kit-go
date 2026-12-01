import type { LucideIcon } from 'lucide-react'

import { Delta } from '@/components/dashboard/delta'
import { Sparkline } from '@/components/dashboard/sparkline'
import { Card, CardContent } from '@/components/ui/card'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

const colours = {
  primary: { tile: 'bg-chart-1', line: 'text-chart-1' },
  secondary: { tile: 'bg-neutral', line: 'text-neutral' },
  accent: { tile: 'bg-success', line: 'text-success' },
  tertiary: { tile: 'bg-warning', line: 'text-warning' },
}

export interface Stat {
  label: string
  /** Already written as it should read, such as "$482,450". */
  value: string
  /** The change on the period before, and the figures behind it; left out where there are none. */
  change?: number
  trend?: number[]
  icon: LucideIcon
  colour: keyof typeof colours
}

export function StatCard({ label, value, change, trend, icon: Icon, colour }: Stat) {
  return (
    <Card role="group" aria-label={label} className="py-4">
      <CardContent className="flex items-start gap-4 px-4">
        <span className={cn('grid size-12 shrink-0 place-items-center rounded-xl text-white', colours[colour].tile)}>
          <Icon className="size-6" aria-hidden />
        </span>
        <div className="grid min-w-0 flex-1 gap-1">
          <p className="truncate font-medium text-muted-foreground">{label}</p>
          <p className="text-2xl leading-none font-bold">{value}</p>
          {change !== undefined && trend && (
            <div className="flex items-end gap-3">
              <Delta percent={change} />
              <Sparkline values={trend} label={tr('Trend of {value}', { value: label.toLowerCase() })} className={cn('flex-1', colours[colour].line)} />
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}
