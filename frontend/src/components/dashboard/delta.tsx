import { ArrowDownIcon, ArrowUpIcon } from 'lucide-react'

import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

/** A change since the period before. The arrow says the direction as well as the colour does. */
export function Delta({ percent, since, className }: { percent: number; since?: string; className?: string }) {
  const up = percent >= 0
  const Icon = up ? ArrowUpIcon : ArrowDownIcon
  return (
    <span className={cn('inline-flex items-center gap-1 whitespace-nowrap', className)}>
      <span className={cn('inline-flex items-center gap-0.5 font-medium', up ? 'text-success-strong' : 'text-destructive')}>
        <Icon className="size-3.5" aria-hidden />
        <span className="sr-only">{up ? tr('Up') : tr('Down')} </span>
        {Math.abs(percent).toFixed(1)}%
      </span>
      {since && <span className="text-muted-foreground">{since}</span>}
    </span>
  )
}
