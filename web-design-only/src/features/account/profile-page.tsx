import { useQuery } from '@tanstack/react-query'
import {
  BellIcon, BriefcaseIcon, Building2Icon, CakeIcon, CalendarIcon, EllipsisIcon, KeyRoundIcon, MailIcon, MapIcon, MapPinIcon,
  PencilIcon, PhoneIcon, ShieldCheckIcon,
} from 'lucide-react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'

import { type ActivityEntry, type Compensation, type Profile, profileApi } from '@/api'
import { Facts, Lines, Part } from '@/components/app/details'
import { PageHeader, Problem } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { useSession } from '@/auth/session'
import { profileKey, useProfile } from '@/features/account/fields'
import { JobInformation } from '@/features/account/job-information'
import { dayOf, initials, longDay, messageOf, timeOf } from '@/lib/format'

const tabs = [
  { id: 'overview', label: 'Overview' },
  { id: 'job', label: 'Job' },
  { id: 'compensation', label: 'Compensation' },
  { id: 'activity', label: 'Activity' },
  { id: 'access', label: 'Access' },
]
const address = (tab: string) => (tab === 'overview' ? '/profile' : `/profile?tab=${tab}`)

export default function ProfilePage() {
  const [search] = useSearchParams()
  const tab = tabs.find((t) => t.id === search.get('tab'))?.id ?? 'overview'
  const { data: profile, error, refetch } = useProfile()

  if (!profile) {
    return (
      <>
        <PageHeader title="Profile" />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return (
    <Card className="gap-0 py-0">
      <TabLinks label="Profile sections" tabs={tabs} current={tab} to={address} />
      <div className="grid lg:grid-cols-[22rem_minmax(0,1fr)]">
        <About profile={profile} />
        <div className="grid min-w-0 content-start gap-10 p-4 md:p-8">
          {tab === 'overview' && (
            <>
              <JobInformation limit={5} viewAll={address('job')} />
              <div className="grid gap-10 xl:grid-cols-2">
                <Activity limit={3} />
                <Pay limit={3} />
              </div>
            </>
          )}
          {tab === 'job' && <JobInformation />}
          {tab === 'compensation' && <Pay />}
          {tab === 'activity' && <Activity />}
          {tab === 'access' && <Access />}
        </div>
      </div>
    </Card>
  )
}

/** Who this is: the side of the page. */
function About({ profile }: { profile: Profile }) {
  const { user } = profile
  const navigate = useNavigate()
  return (
    <aside aria-label="About you" className="grid content-start gap-5 border-b p-4 md:p-8 lg:border-r lg:border-b-0">
      <div className="flex justify-end gap-1 lg:-mt-4 lg:-mr-4">
        <Link to="/settings/profile" className={buttonVariants({ variant: 'outline', size: 'sm' })} aria-label="Edit profile">
          <PencilIcon />
          Edit
        </Link>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label="Profile actions" />}>
            <EllipsisIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-44">
            <DropdownMenuItem onClick={() => navigate('/settings/security')}><KeyRoundIcon />Security settings</DropdownMenuItem>
            <DropdownMenuItem onClick={() => navigate('/settings/notifications')}><BellIcon />Notification settings</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <div className="-mt-4 flex items-center gap-4">
        <span aria-hidden className="grid size-24 shrink-0 place-items-center rounded-2xl bg-primary-soft text-3xl font-bold text-primary-strong">
          {initials(user.name)}
        </span>
        <div className="grid min-w-0 gap-1">
          <h1 className="text-2xl font-bold tracking-tight break-words">{user.name}</h1>
          <p className="text-muted-foreground">{profile.employeeCode ? `#${profile.employeeCode}` : user.roleName}</p>
        </div>
      </div>
      <Facts title="About" facts={[{ icon: PhoneIcon, label: 'Phone', value: user.phone }, { icon: MailIcon, label: 'Email', value: user.email }]} />
      <Facts
        title="Address"
        facts={[
          { icon: MapIcon, label: 'Address', value: profile.address },
          { icon: Building2Icon, label: 'City', value: profile.city },
          { icon: MapPinIcon, label: 'Postcode', value: profile.postcode },
        ]}
      />
      <Facts
        title="Employee details"
        facts={[
          { icon: CakeIcon, label: 'Date of birth', value: profile.dateOfBirth && longDay(profile.dateOfBirth) },
          { icon: ShieldCheckIcon, label: 'Role', value: user.roleName },
          { icon: BriefcaseIcon, label: 'Title', value: user.jobTitle },
          { icon: CalendarIcon, label: 'Hire date', value: profile.startDate && longDay(profile.startDate) },
        ]}
      />
    </aside>
  )
}

function Loaded<T>({ query, children }: { query: { data?: T; error: unknown; refetch: () => unknown }; children: (data: T) => React.ReactNode }) {
  if (query.error) return <Problem retry={() => void query.refetch()}>{messageOf(query.error)}</Problem>
  return query.data === undefined ? <Skeleton className="h-40" /> : children(query.data)
}

function Activity({ limit }: { limit?: number }) {
  const query = useQuery({ queryKey: [...profileKey, 'activity'], queryFn: profileApi.activity })
  return (
    <Part title="Activity" viewAll={limit !== undefined && query.data && query.data.length > limit ? address('activity') : undefined}>
      <Loaded<ActivityEntry[]> query={query}>
        {(entries) => (
          <Lines
            empty="Nothing yet."
            items={entries.slice(0, limit).map((e) => ({
              id: e.id,
              person: e.actor,
              main: (
                <>
                  <strong className="font-semibold">{e.actor}</strong> <span className="text-muted-foreground">{e.action} on</span>{' '}
                  <strong className="font-medium">{dayOf(e.at)}</strong>
                </>
              ),
              note: timeOf(e.at),
            }))}
          />
        )}
      </Loaded>
    </Part>
  )
}

const money = (c: Compensation) => `${c.amount.toLocaleString('en-US', { minimumFractionDigits: 2 })} ${c.currency}`

function Pay({ limit }: { limit?: number }) {
  const query = useQuery({ queryKey: [...profileKey, 'compensation'], queryFn: profileApi.compensation })
  return (
    <Part title="Compensation" viewAll={limit !== undefined && query.data && query.data.length > limit ? address('compensation') : undefined}>
      <Loaded<Compensation[]> query={query}>
        {(rows) => (
          <Lines
            empty="Nothing recorded."
            items={rows.slice(0, limit).map((c) => ({
              id: c.id,
              main: <strong className="font-semibold">{money(c)} per {c.period}</strong>,
              note: <>Effective date on <span className="text-foreground">{longDay(c.effectiveDate)}</span></>,
            }))}
          />
        )}
      </Loaded>
    </Part>
  )
}

/** What your role lets you do, by area. */
function Access() {
  const { user, permissions } = useSession()
  const areas = [...new Set(permissions.map((p) => p.split('.')[0]))]
  const title = (word: string) => word.charAt(0).toUpperCase() + word.slice(1)
  return (
    <Part title="Access">
      <p className="text-muted-foreground">Your role is {user.roleName}.</p>
      <Lines
        empty="Your role has no permissions."
        items={areas.map((area) => ({
          id: area,
          main: <strong className="font-semibold">{title(area)}</strong>,
          note: permissions.filter((p) => p.startsWith(`${area}.`)).map((p) => title(p.slice(area.length + 1))).join(', '),
        }))}
      />
    </Part>
  )
}
