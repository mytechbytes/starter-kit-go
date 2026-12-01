import { useQuery } from '@tanstack/react-query'
import {
  BellIcon, BriefcaseIcon, Building2Icon, CakeIcon, CalendarIcon, ClockIcon, EllipsisIcon, GlobeIcon, KeyRoundIcon,
  LanguagesIcon, MailIcon, MapIcon, MapPinIcon, PencilIcon, PhoneIcon, ShieldCheckIcon, TagIcon,
} from 'lucide-react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'

import { type ActivityEntry, type Profile, profileApi } from '@/api'
import { Avatar } from '@/components/app/avatar'
import { Facts, Lines, Part } from '@/components/app/details'
import { PageHeader, Problem } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import { partsOf } from '@/auth/permissions'
import { useSession } from '@/auth/session'
import { profileKey, useProfile } from '@/features/account/fields'
import { useLanguageOptions } from '@/features/language/model'
import { ModulePanels } from '@/components/app/module-places'
import { countryName } from '@/features/auth/countries'
import { dayOf, longDay, messageOf, onDay, timeOf } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

const tabs = [
  { id: 'overview', label: msg('Overview') },
  { id: 'activity', label: msg('Activity') },
  { id: 'access', label: msg('Access') },
]
const address = (tab: string) => (tab === 'overview' ? '/profile' : `/profile?tab=${tab}`)

export default function ProfilePage() {
  const [search] = useSearchParams()
  const tab = tabs.find((t) => t.id === search.get('tab'))?.id ?? 'overview'
  const { data: profile, error, refetch } = useProfile()

  if (!profile) {
    return (
      <>
        <PageHeader title={tr('Profile')} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return (
    <Card className="gap-0 py-0">
      <h1 className="sr-only">{tr('Profile')}</h1>
      <TabLinks label={tr('Profile sections')} tabs={tabs} current={tab} to={address} />
      <div className="grid lg:grid-cols-[22rem_minmax(0,1fr)]">
        <About profile={profile} />
        <div className="grid min-w-0 content-start gap-10 p-4 md:p-8">
          {tab === 'overview' && (
            <>
              <ModulePanels place="profile" />
              {profile.completion.percent < 100 && <Completion completion={profile.completion} />}
              <div className="grid gap-10 xl:grid-cols-2">
                <Teams />
                <Activity limit={3} />
              </div>
            </>
          )}
          {tab === 'activity' && <Activity />}
          {tab === 'access' && <Access />}
        </div>
      </div>
    </Card>
  )
}

/** Who this is: the side of the page. */
function About({ profile }: { profile: Profile }) {
  const languages = useLanguageOptions()
  const { user } = profile
  const navigate = useNavigate()
  return (
    <aside aria-label={tr('About you')} className="grid content-start gap-5 border-b p-4 md:p-8 lg:border-r lg:border-b-0">
      <div className="flex justify-end gap-1 lg:-mt-4 lg:-mr-4">
        <Link to="/settings/profile" className={buttonVariants({ variant: 'outline', size: 'sm' })} aria-label={tr('Edit profile')}>
          <PencilIcon />{tr('Edit')}</Link>
        <DropdownMenu>
          <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={tr('Profile actions')} />}>
            <EllipsisIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-44">
            <DropdownMenuItem onClick={() => navigate('/settings/security')}><KeyRoundIcon />{tr('Security settings')}</DropdownMenuItem>
            <DropdownMenuItem onClick={() => navigate('/settings/notifications')}><BellIcon />{tr('Notification settings')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <div className="-mt-4 flex items-center gap-4">
        <Avatar name={user.name} url={user.avatarUrl} className="size-24 rounded-2xl text-3xl" />
        <div className="grid min-w-0 gap-1">
          <h1 className="text-2xl font-bold tracking-tight break-words">{user.name}</h1>
          <p className="text-muted-foreground">{tr(user.roleName)}</p>
        </div>
      </div>
      <Facts
        title={tr('About')}
        facts={[
          { icon: PhoneIcon, label: tr('Phone'), value: user.phone },
          { icon: MailIcon, label: tr('Email'), value: user.email && !user.emailVerified ? `${user.email} (not confirmed)` : user.email },
        ]}
      />
      <Facts
        title={tr('Address')}
        facts={[
          { icon: MapIcon, label: tr('Address'), value: profile.address },
          { icon: Building2Icon, label: tr('City'), value: profile.city },
          { icon: MapPinIcon, label: tr('Postcode'), value: profile.postcode },
          { icon: GlobeIcon, label: tr('Country'), value: profile.country && countryName(profile.country) },
        ]}
      />
      <Facts
        title={tr('Details')}
        facts={[
          { icon: CakeIcon, label: tr('Date of birth'), value: profile.dateOfBirth && longDay(profile.dateOfBirth) },
          { icon: ShieldCheckIcon, label: tr('Role'), value: tr(user.roleName) },
          { icon: BriefcaseIcon, label: tr('Title'), value: user.jobTitle },
          { icon: Building2Icon, label: tr('Company'), value: profile.company },
          { icon: ClockIcon, label: tr('Time zone'), value: profile.timezone.replaceAll('_', ' ') },
          { icon: LanguagesIcon, label: tr('Language'), value: languages.find((l) => l.value === profile.language)?.label ?? profile.language },
          ...profile.fields.map((f) => ({ icon: TagIcon, label: f.label, value: profile.customFields[f.key] })),
          { icon: CalendarIcon, label: tr('Member since'), value: onDay(user.createdAt) },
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
    <Part title={tr('Activity')} viewAll={limit !== undefined && query.data && query.data.length > limit ? address('activity') : undefined}>
      <Loaded<ActivityEntry[]> query={query}>
        {(entries) => (
          <Lines
            empty={tr('Nothing yet.')}
            items={entries.slice(0, limit).map((e) => ({
              id: e.id,
              person: e.actor,
              main: (
                <>
                  <strong className="font-semibold">{e.actor}</strong> <span className="text-muted-foreground">{tr('{action} on', { action: e.action })}</span>{' '}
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

function Completion({ completion }: { completion: Profile['completion'] }) {
  return (
    <Part title={tr('Complete your profile')}>
      <div
        role="progressbar"
        aria-label={tr('Profile completion')}
        aria-valuenow={completion.percent}
        aria-valuemin={0}
        aria-valuemax={100}
        className="h-2 overflow-hidden rounded-full bg-muted"
      >
        <svg aria-hidden width="100%" height="100%" className="text-primary"><rect width={`${completion.percent}%`} height="100%" fill="currentColor" /></svg>
      </div>
      <p>
        <strong className="font-semibold">{tr('{percent}% complete.', { percent: completion.percent })}</strong>{' '}
        <span className="text-muted-foreground">{tr('Still missing: {value}.', { value: completion.missing.join(', ').toLowerCase() })}</span>
      </p>
      <Link to="/settings/profile" className="self-start text-sm font-medium text-primary-strong hover:underline">{tr('Fill in your profile →')}</Link>
    </Part>
  )
}

function Teams() {
  const { teams } = useSession()
  return (
    <Part title={tr('Teams')}>
      <Lines
        empty={tr('You are not in a team yet.')}
        items={teams.map((team) => ({
          id: team.id,
          person: team.name,
          main: <Link to={`/teams/${team.id}`} className="font-semibold hover:underline">{team.name}</Link>,
          note: team.isPersonal ? tr('{roleName} · Personal', { roleName: tr(team.roleName) }) : tr(team.roleName),
        }))}
      />
    </Part>
  )
}

const title = (word: string) => word.charAt(0).toUpperCase() + word.slice(1)

/** Permissions by module, each said as "Read user". */
function byModule(permissions: string[]) {
  const parts = permissions.map(partsOf)
  return [...new Set(parts.map((p) => p.module))].map((module) => ({
    id: module,
    main: <strong className="font-semibold">{tr(title(module))}</strong>,
    // Each phrase is looked up whole, as other languages order the words their own way (the server's wording).
    note: parts.filter((p) => p.module === module).map((p) => tr(`${title(p.action)} ${p.scope === 'own' ? 'own ' : ''}${p.resource}`)).join(', '),
  }))
}

/** What your roles let you do. */
function Access() {
  const { user, permissions, teams, activeTeamId, teamPermissions } = useSession()
  const team = teams.find((t) => t.id === activeTeamId)
  return (
    <>
      <Part title={tr('Access')}>
        <p className="text-muted-foreground">{tr('Your role is {roleName}.', { roleName: tr(user.roleName) })}</p>
        <Lines empty={tr('Your role has no permissions.')} items={byModule(permissions)} />
      </Part>
      {team && (
        <Part title={tr('In {name}', { name: team.name })}>
          <p className="text-muted-foreground">{tr('Your role in this team is {roleName}.', { roleName: tr(team.roleName) })}</p>
          <Lines empty={tr('Your role has no permissions.')} items={byModule(teamPermissions)} />
        </Part>
      )}
    </>
  )
}
