import { useQuery } from '@tanstack/react-query'
import { ActivityIcon, CalendarDaysIcon, ChartColumnIcon, CircleCheckIcon, LayoutGridIcon, ShoppingBagIcon, TriangleAlertIcon, UsersRoundIcon } from 'lucide-react'
import { useSearchParams } from 'react-router-dom'

import { dashboardApi } from '@/api'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SelectOne } from '@/components/app/select-one'
import { ColumnChart, ComparisonChart, DonutChart } from '@/components/dashboard/charts'
import { Delta } from '@/components/dashboard/delta'
import { ActivityFeed, Ranking } from '@/components/dashboard/lists'
import { Panel } from '@/components/dashboard/panel'
import { StatCard } from '@/components/dashboard/stat-card'
import { Skeleton } from '@/components/ui/skeleton'
import { activityLooks, otherIcon, statIcons } from '@/features/dashboard/icons'
import { ago, compact, compactCurrency, currency, messageOf, number, shortDay } from '@/lib/format'
import { cn } from '@/lib/utils'

const ranges = { '7d': 'Last 7 days', '30d': 'Last 30 days', '90d': 'Last 90 days' }
type Range = keyof typeof ranges
const isRange = (value: string | null): value is Range => value !== null && Object.hasOwn(ranges, value)
const written = { number, compact, currency }

export default function DashboardPage() {
  const [address, setAddress] = useSearchParams()
  const asked = address.get('range')
  const range: Range = isRange(asked) ? asked : '30d'
  const { data, error, refetch, isPlaceholderData } = useQuery({
    queryKey: ['dashboard', range],
    queryFn: () => dashboardApi.get(range),
    placeholderData: (before) => before,
  })

  return (
    <>
      <PageHeader
        title="Dashboard"
        description="Overview of your platform activity and performance"
        actions={
          <div className="flex items-center gap-2 rounded-xl border bg-card py-1 pr-1 pl-3">
            <CalendarDaysIcon className="size-4 text-neutral" aria-hidden />
            <SelectOne
              label="Period"
              size="sm"
              value={range}
              options={Object.entries(ranges).map(([value, label]) => ({ value, label }))}
              onChange={(value) => setAddress(value === '30d' ? {} : { range: value }, { replace: true })}
            />
          </div>
        }
      />
      {error && <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>}
      {!data ? (
        !error && (
          <div role="status" aria-label="Loading" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {[0, 1, 2, 3].map((n) => <Skeleton key={n} className="h-28" />)}
            <Skeleton className="h-80 sm:col-span-2 xl:col-span-4" />
          </div>
        )
      ) : (
        <div className={cn('grid gap-4', isPlaceholderData && 'opacity-60')}>
          <div className="grid gap-4 sm:grid-cols-2 2xl:grid-cols-4">
            {data.stats.map((s) => (
              <StatCard key={s.id} label={s.label} value={written[s.format](s.value)} change={s.change} trend={s.trend} icon={statIcons[s.icon] ?? otherIcon} colour={s.color} />
            ))}
          </div>

          <div className="grid gap-4 lg:grid-cols-2 2xl:grid-cols-12">
            <Panel
              title="Platform performance"
              icon={ChartColumnIcon}
              className="lg:col-span-2 2xl:col-span-6"
              table={{ head: ['Day', 'This period', 'Previous period'], rows: data.performance.map((p) => [shortDay(p.date), number(p.current), number(p.previous)]) }}
            >
              <ComparisonChart points={data.performance.map((p) => ({ ...p, label: shortDay(p.date) }))} />
            </Panel>
            <Panel
              title="Asset ingestion"
              icon={ActivityIcon}
              badge={<Status tone="good">Live</Status>}
              className="2xl:col-span-3"
              table={{ head: ['Day', 'Assets'], rows: data.ingestion.days.map((d) => [shortDay(d.date), number(d.value)]) }}
            >
              <div className="flex items-start gap-3">
                <div className="grid gap-1">
                  <p className="text-3xl leading-none font-bold">{number(data.ingestion.total)}</p>
                  <p className="text-muted-foreground">assets processed</p>
                  <Delta percent={data.ingestion.change} since="vs the period before" />
                </div>
                <span className={cn('ml-auto grid justify-items-center gap-1 text-center text-xs font-semibold', data.ingestion.healthy ? 'text-success-strong' : 'text-warning-strong')}>
                  <span className={cn('grid size-12 place-items-center rounded-full', data.ingestion.healthy ? 'bg-success-soft' : 'bg-warning-soft')}>
                    {data.ingestion.healthy ? <CircleCheckIcon className="size-7" aria-hidden /> : <TriangleAlertIcon className="size-7" aria-hidden />}
                  </span>
                  {data.ingestion.healthy ? 'Healthy' : 'Delayed'}
                </span>
              </div>
              <ColumnChart points={data.ingestion.days.map((d) => ({ label: shortDay(d.date), value: d.value }))} name="Assets" />
            </Panel>
            <Panel title="Recent activity" viewAll="/analytics" className="2xl:col-span-3">
              <ActivityFeed
                items={data.activity.map((a) => ({
                  id: a.id,
                  title: a.title,
                  detail: a.detail,
                  ago: ago(a.at),
                  ...(activityLooks[a.type] ?? { icon: otherIcon, colour: 'secondary' as const }),
                }))}
              />
            </Panel>
          </div>

          <div className="grid gap-4 lg:grid-cols-2 2xl:grid-cols-3">
            <Panel title="Top collections" icon={LayoutGridIcon} viewAll="/collections">
              <Ranking
                pictured
                items={data.collections.map((c) => ({ ...c, detail: `${compact(c.assets)} assets · ${compact(c.sales)} sales` }))}
              />
            </Panel>
            <Panel
              title="Sales by licence type"
              icon={ShoppingBagIcon}
              table={{ head: ['Licence', 'Sales'], rows: data.licences.parts.map((p) => [p.name, currency(p.value)]) }}
            >
              <DonutChart parts={data.licences.parts} total={compactCurrency(data.licences.total)} totalLabel="Total sales" />
            </Panel>
            <Panel title="Top publishers" icon={UsersRoundIcon} viewAll="/analytics" className="lg:col-span-2 2xl:col-span-1">
              <Ranking items={data.publishers.map((p) => ({ id: p.id, name: p.name, value: currency(p.revenue), change: p.change }))} />
            </Panel>
          </div>
        </div>
      )}
    </>
  )
}
