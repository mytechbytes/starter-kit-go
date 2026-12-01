// A titled box of the dashboard. A chart in it can also be read as a table.
import { ChartColumnIcon, type LucideIcon, Table2Icon } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { Link } from 'react-router-dom'

import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

export interface TableData {
  head: string[]
  rows: (string | number)[][]
}

export function Panel({ title, icon: Icon, badge, viewAll, table, className, children }: {
  title: string
  icon?: LucideIcon
  badge?: ReactNode
  /** Where "View all" leads. */
  viewAll?: string
  /** The chart's numbers, for reading without the chart. */
  table?: TableData
  className?: string
  children: ReactNode
}) {
  const [asTable, setAsTable] = useState(false)
  return (
    <Card className={cn('min-w-0', className)}>
      <CardContent className="flex flex-1 flex-col gap-4">
        <section aria-label={title} className="flex flex-1 flex-col gap-4">
          <div className="flex flex-wrap items-center gap-2">
            {Icon && <Icon className="size-5 text-primary" aria-hidden />}
            <h2 className="text-base font-semibold">{title}</h2>
            {badge}
            <span className="flex-1" />
            {viewAll && (
              <Link to={viewAll} className="text-sm font-medium text-primary-strong hover:underline" aria-label={tr('View all: {title}', { title })}>{tr('View all →')}</Link>
            )}
            {table && (
              <Button variant="ghost" size="icon-sm" aria-pressed={asTable} aria-label={tr('Show {title} as a table', { title })} onClick={() => setAsTable(!asTable)}>
                {asTable ? <ChartColumnIcon /> : <Table2Icon />}
              </Button>
            )}
          </div>
          {asTable && table ? (
            <div className="max-h-72 overflow-auto">
              <Table>
                <TableHeader>
                  <TableRow>{table.head.map((h) => <TableHead key={h}>{h}</TableHead>)}</TableRow>
                </TableHeader>
                <TableBody>
                  {table.rows.map((row) => (
                    <TableRow key={String(row[0])}>{row.map((cell, i) => <TableCell key={table.head[i]} className="tabular-nums">{cell}</TableCell>)}</TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          ) : (
            children
          )}
        </section>
      </CardContent>
    </Card>
  )
}
