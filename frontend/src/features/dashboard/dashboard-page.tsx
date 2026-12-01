// How the platform is doing. Each part is shown to those who may see what it counts.
import { useQuery } from '@tanstack/react-query'
import {
  ActivityIcon, CalendarDaysIcon, ChartColumnIcon, CircleCheckIcon, HeartPulseIcon, MailIcon, TriangleAlertIcon,
  UserCheckIcon, UserPlusIcon, UsersIcon, UsersRoundIcon,
} from 'lucide-react'
import { useSearchParams } from 'react-router-dom'

import { type DashboardData, dashboardApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SelectOne } from '@/components/app/select-one'
import { ColumnChart, ComparisonChart } from '@/components/dashboard/charts'
import { Delta } from '@/components/dashboard/delta'
import { ActivityFeed, Ranking } from '@/components/dashboard/lists'
import { Panel } from '@/components/dashboard/panel'
import { StatCard } from '@/components/dashboard/stat-card'
import { Skeleton } from '@/components/ui/skeleton'
import { lookOf } from '@/features/dashboard/icons'
import { ago, count, messageOf, number, onDay, shortDay } from '@/lib/format'
import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'
import { ModulePanels } from '@/components/app/module-places'

const ranges = { '7d': msg('Last 7 days'), '30d': msg('Last 30 days'), '90d': msg('Last 90 days') }
type Range = keyof typeof ranges
const isRange = (value: string | null): value is Range => value !== null && Object.hasOwn(ranges, value)

const parts: Record<string, string> = {
  database: msg('Database'), schema: msg('Database version'), cache: msg('Cache'), storage: msg('File storage'), worker: msg('Background worker'),
  messages: msg('Email and text messages'),
}
const states = { ok: ['good', msg('Working')], degraded: ['warn', msg('Needs attention')], down: ['bad', msg('Not working')] } as const

function Health({ health }: { health: DashboardData['health'] }) {
  return (
    <ul className="grid divide-y">
      {health.map((h) => (
        <li key={h.name} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2.5 first:pt-0 last:pb-0">
          <span className="flex-1 font-medium">{tr(parts[h.name] ?? h.name)}</span>
          <Status tone={states[h.status][0]}>{states[h.status][1]}</Status>
          {h.detail && <p className="w-full text-xs text-muted-foreground">{tr(h.detail)}</p>}
        </li>
      ))}
    </ul>
  )
}

function Figures({ data }: { data: DashboardData }) {
  const can = useCan()
  const { totals } = data
  return (
    <>
      <div className="grid gap-4 sm:grid-cols-2 2xl:grid-cols-4">
        <StatCard label={tr('Total users')} value={number(totals.users)} change={data.users.change} trend={data.users.trend} icon={UsersIcon} colour="primary" />
        <StatCard label={tr('Active users')} value={number(totals.activeUsers)} icon={UserCheckIcon} colour="accent" />
        <StatCard label={tr('Teams')} value={number(totals.teams)} change={data.teams.change} trend={data.teams.trend} icon={UsersRoundIcon} colour="secondary" />
        <StatCard label={tr('Pending invitations')} value={number(totals.invitations)} icon={MailIcon} colour="tertiary" />
        <ModulePanels place="dashboard-figures" data={data} />
      </div>

      <div className="grid gap-4 lg:grid-cols-2 2xl:grid-cols-12">
        <Panel
          title={tr('New registrations')}
          icon={ChartColumnIcon}
          className="lg:col-span-2 2xl:col-span-6"
          table={{ head: [tr('Day'), tr('This period'), tr('Previous period')], rows: data.registrations.map((p) => [shortDay(p.date), number(p.current), number(p.previous)]) }}
        >
          <ComparisonChart points={data.registrations.map((p) => ({ ...p, label: shortDay(p.date) }))} />
        </Panel>
        <Panel
          title={tr('Sign-ins')}
          icon={ActivityIcon}
          className={data.activity ? '2xl:col-span-3' : 'lg:col-span-2 2xl:col-span-6'}
          table={{ head: [tr('Day'), tr('Sign-ins')], rows: data.signIns.days.map((d) => [shortDay(d.date), number(d.value)]) }}
        >
          <div className="flex items-start gap-3">
            <div className="grid gap-1">
              <p className="text-3xl leading-none font-bold">{number(data.signIns.total)}</p>
              <p className="text-muted-foreground">{tr('successful sign-ins')}</p>
              <Delta percent={data.signIns.change} since={tr('vs the period before')} />
            </div>
            <Overall health={data.health} />
          </div>
          <ColumnChart points={data.signIns.days.map((d) => ({ label: shortDay(d.date), value: d.value }))} name={tr('Sign-ins')} />
        </Panel>
        {data.activity && (
          <Panel title={tr('Recent activity')} className="2xl:col-span-3" viewAll={can(may.viewAudit) ? '/admin/audit' : undefined}>
            {data.activity.length === 0 ? (
              <p className="text-muted-foreground">{tr('Nothing yet.')}</p>
            ) : (
              <ActivityFeed
                items={data.activity.map((a) => ({
                  id: a.id,
                  title: `${a.actor || tr('The system')} ${tr(a.description)}`,
                  detail: a.targetName,
                  ago: ago(a.at),
                  ...lookOf(a.action),
                }))}
              />
            )}
          </Panel>
        )}
      </div>

      <div className="grid gap-4 lg:grid-cols-2 2xl:grid-cols-4">
        {data.recentUsers && (
          <Panel title={tr('Recent registrations')} icon={UserPlusIcon} viewAll={can(may.viewUsers) ? '/users?sort=-createdAt' : undefined}>
            <Ranking items={data.recentUsers.map((u) => ({ id: u.id, name: u.name, detail: u.email ?? u.phone ?? '', value: onDay(u.createdAt) }))} />
          </Panel>
        )}
        {data.largestTeams && (
          <Panel title={tr('Largest teams')} icon={UsersRoundIcon} viewAll={can(may.viewAllTeams) ? '/admin/teams?sort=-members' : undefined}>
            {data.largestTeams.length === 0 ? (
              <p className="text-muted-foreground">{tr('No teams yet.')}</p>
            ) : (
              <Ranking items={data.largestTeams.map((t) => ({ id: t.id, name: t.name, value: count(t.members, 'member') }))} />
            )}
          </Panel>
        )}
        <ModulePanels place="dashboard-charts" data={data} />
        <Panel title={tr('System health')} icon={HeartPulseIcon}>
          <Health health={data.health} />
        </Panel>
      </div>
    </>
  )
}

/** One word for everything the application depends on; the panel below says which part. */
function Overall({ health }: { health: DashboardData['health'] }) {
  const well = health.every((h) => h.status === 'ok')
  return (
    <span className={cn('ml-auto grid justify-items-center gap-1 text-center text-xs font-semibold', well ? 'text-success-strong' : 'text-warning-strong')}>
      <span className={cn('grid size-12 place-items-center rounded-full', well ? 'bg-success-soft' : 'bg-warning-soft')}>
        {well ? <CircleCheckIcon className="size-7" aria-hidden /> : <TriangleAlertIcon className="size-7" aria-hidden />}
      </span>
      {well ? tr('Healthy') : tr('Check health')}
    </span>
  )
}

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
        title={tr('Dashboard')}
        description={tr('Overview of your platform’s people, teams and payments')}
        actions={
          <div className="flex items-center gap-2 rounded-xl border bg-card py-1 pr-1 pl-3">
            <CalendarDaysIcon className="size-4 text-neutral" aria-hidden />
            <SelectOne
              label={tr('Period')}
              size="sm"
              value={range}
              options={Object.entries(ranges).map(([value, label]) => ({ value, label }))}
              onChange={(value) => setAddress(value === '30d' ? {} : { range: value }, { replace: true })}
            />
          </div>
        }
      />
      <ModulePanels place="dashboard" />
      {error && <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>}
      {!data ? (
        !error && (
          <div role="status" aria-label={tr('Loading')} className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {[0, 1, 2, 3].map((n) => <Skeleton key={n} className="h-28" />)}
            <Skeleton className="h-80 sm:col-span-2 xl:col-span-4" />
          </div>
        )
      ) : (
        <div className={cn('grid gap-4', isPlaceholderData && 'opacity-60')}>
          <Figures data={data} />
        </div>
      )}
    </>
  )
}
