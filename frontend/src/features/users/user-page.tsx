// One account: its details to change, its teams, what happened to it, where it is signed in and how it came to be.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  CalendarIcon, CheckCircle2Icon, KeyRoundIcon, LogInIcon, MailIcon, PhoneIcon, ShieldCheckIcon, UserPlusIcon,
} from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'

import { type UserDetail, usersApi } from '@/api'
import { may } from '@/auth/permissions'
import { sessionKey, useCan, useSession } from '@/auth/session'
import { rowsFor, useRunAction } from '@/components/app/actions'
import { type Fact, Facts, Lines } from '@/components/app/details'
import { ColumnsForm, TextField } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { deviceName, methodName } from '@/features/security/sessions'
import { useAccountActions, useUserActions } from '@/features/users/actions'
import { SignInHelp } from '@/features/users/recovery'
import { SupportView } from '@/features/users/support-view'
import { RoleField, UserBadge, userKey, userRules } from '@/features/users/model'
import { ago, count, messageOf, onDay, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

const back = { to: '/users', label: msg('Users') }

const tabs = [
  { id: 'details', label: msg('Details') },
  { id: 'teams', label: msg('Teams') },
  { id: 'activity', label: msg('Activity') },
  { id: 'sessions', label: msg('Sessions') },
  { id: 'registration', label: msg('Registration') },
]

/** A part of the page that is asked for only when it is opened. */
function Loaded<T>({ query, children }: { query: { data: T | undefined; error: unknown; refetch: () => unknown }; children: (data: T) => React.ReactNode }) {
  if (query.error) return <Problem retry={() => void query.refetch()}>{messageOf(query.error)}</Problem>
  if (query.data === undefined) return <Skeleton className="h-40" />
  return <>{children(query.data)}</>
}

function Details({ account }: { account: UserDetail }) {
  const client = useQueryClient()
  const can = useCan()
  const { user: me } = useSession()
  const { user } = account
  const own = user.id === me.id
  // A form is made again after each save: what it shows then is what the server holds, and an address still waiting to
  // be confirmed is not shown as saved.
  const [saves, setSaves] = useState(0)
  // One's own names may be changed here; the server refuses the rest.
  const mayEdit = can(may.updateUsers) && (account.manageable || own)
  if (!mayEdit) {
    return (
      <div className="grid gap-5">
        <p className="text-muted-foreground">
          {can(may.updateUsers) ? tr('This person can do more than you can, so you cannot change their account.') : tr('You can look at this user, not change them.')}
        </p>
        <Facts
          title={tr('Details')}
          facts={[
            { icon: MailIcon, label: tr('Email'), value: user.email },
            { icon: PhoneIcon, label: tr('Mobile'), value: user.phone },
            { icon: ShieldCheckIcon, label: tr('Role'), value: tr(user.roleName) },
          ]}
        />
      </div>
    )
  }
  const current = user.roleId ? { value: user.roleId, label: user.roleName } : undefined
  const values = {
    name: user.name,
    firstName: account.firstName,
    lastName: account.lastName,
    jobTitle: user.jobTitle ?? '',
    company: account.company ?? '',
    email: user.email ?? '',
    roleId: user.roleId ?? '',
  }
  return (
    <ColumnsForm
      // A change made elsewhere on the page starts the form again.
      key={`${saves} ${JSON.stringify(values)}`}
      schema={userRules}
      defaultValues={values}
      onSubmit={async (input) => {
        const saved = await usersApi.update(user.id, input)
        client.setQueryData([userKey, 'one', user.id], saved)
        toast.success(tr('Saved {name}.', { name: saved.user.name }))
        if (saved.emailProposed) {
          toast.info(tr('A link was sent to {email}. The address changes when {name} follows it.', { email: input.email, name: saved.user.name }))
        }
        await client.invalidateQueries({ queryKey: [userKey] })
        if (own) await client.invalidateQueries({ queryKey: sessionKey })
        // After the form has taken what was typed as saved, so that the new one replaces it.
        setTimeout(() => setSaves((n) => n + 1))
      }}
    >
      <div className="sm:col-span-6"><TextField name="name" label={tr('Display name')} autoComplete="off" /></div>
      <div className="sm:col-span-3"><TextField name="firstName" label={tr('First name')} autoComplete="off" /></div>
      <div className="sm:col-span-3"><TextField name="lastName" label={tr('Last name')} autoComplete="off" /></div>
      <div className="sm:col-span-3"><TextField name="jobTitle" label={tr('Job title')} autoComplete="off" /></div>
      <div className="sm:col-span-3"><TextField name="company" label={tr('Company')} autoComplete="off" /></div>
      <div className="sm:col-span-3">
        <TextField
          name="email"
          label={tr('Email')}
          type="email"
          autoComplete="off"
          readOnly={own || (user.status !== 'active' && user.status !== 'invited')}
          description={
            own ? tr('Change your own address under Security.')
              : user.status === 'active' ? tr('A new address takes effect when they follow the link sent to it.')
                : undefined
          }
        />
      </div>
      <div className="sm:col-span-3"><RoleField current={current} own={own} /></div>
    </ColumnsForm>
  )
}

function Teams({ userId }: { userId: string }) {
  const can = useCan()
  const query = useQuery({ queryKey: [userKey, 'one', userId, 'teams'], queryFn: () => usersApi.teams(userId) })
  return (
    <Loaded query={query}>
      {(teams) => (
        <Lines
          empty={tr('Not in any team.')}
          items={teams.map((t) => ({
            id: t.teamId,
            person: t.teamName,
            main: can(may.viewAllTeams)
              ? <Link to={`/admin/teams/${t.teamId}`} className="font-semibold hover:underline">{t.teamName}</Link>
              : <strong className="font-semibold">{t.teamName}</strong>,
            note: [
              t.isOwner ? tr('Owner') : tr(t.roleName), t.isPersonal && tr('Personal'), t.status === 'suspended' && tr('Suspended'), t.archivedAt && tr('Archived'),
            ].filter(Boolean).join(' · '),
          }))}
        />
      )}
    </Loaded>
  )
}

function Activity({ userId }: { userId: string }) {
  const can = useCan()
  const query = useQuery({
    queryKey: [userKey, 'one', userId, 'activity'],
    queryFn: () => usersApi.activity(userId, { page: 1, pageSize: 20, sort: '-at', search: '', filters: {} }),
  })
  return (
    <Loaded query={query}>
      {({ items, total }) => (
        <div className="grid gap-3">
          <Lines
            empty={tr('Nothing recorded yet.')}
            items={items.map((e) => ({
              id: e.id,
              main: <><strong className="font-semibold">{e.actor || tr('The system')}</strong> {tr(e.description)}{e.targetName && e.targetName !== e.actor ? ` · ${e.targetName}` : ''}</>,
              note: when(e.at),
            }))}
          />
          <p className="text-muted-foreground">
            {total > items.length && tr('The newest {count} of {count2}. ', { count: items.length, count2: count(total, 'entry', 'entries') })}
            {can(may.viewAudit) && <Link to={`/admin/audit?userId=${userId}`} className="font-medium text-primary-strong hover:underline">{tr('See them in the audit log')}</Link>}
          </p>
        </div>
      )}
    </Loaded>
  )
}

function Sessions({ userId }: { userId: string }) {
  const query = useQuery({ queryKey: [userKey, 'one', userId, 'sessions'], queryFn: () => usersApi.sessions(userId) })
  return (
    <Loaded query={query}>
      {(sessions) => (
        <Lines
          empty={tr('Not signed in anywhere.')}
          items={sessions.map((s) => ({
            id: s.id,
            main: <strong className="font-semibold">{deviceName(s)}</strong>,
            note: tr('Signed in {when} with {value}{value2}. Last active {ago}.', { when: when(s.createdAt), value: methodName(s.method), value2: s.ip ? tr(' from {ip}', { ip: s.ip }) : '', ago: ago(s.lastActiveAt) }),
          }))}
        />
      )}
    </Loaded>
  )
}

function Registration({ account }: { account: UserDetail }) {
  const { registration: r, user } = account
  const facts: Fact[] = [
    { icon: CalendarIcon, label: tr('Account made'), value: when(user.createdAt) },
    { icon: UserPlusIcon, label: tr('Added by'), value: r.addedBy || tr('Joined by themself') },
    ...(r.invitedAt ? [{ icon: MailIcon, label: tr('Invitation sent'), value: when(r.invitedAt) }] : []),
    ...(r.invitationExpiresAt ? [{ icon: MailIcon, label: tr('Invitation open until'), value: when(r.invitationExpiresAt) }] : []),
    ...(r.acceptedAt ? [{ icon: CheckCircle2Icon, label: tr('Invitation accepted'), value: when(r.acceptedAt) }] : []),
    { icon: LogInIcon, label: tr('First sign-in'), value: r.firstSignInAt ? tr('{when} with {method}', { when: when(r.firstSignInAt), method: methodName(r.firstMethod) }) : tr('Never') },
    { icon: MailIcon, label: tr('Email confirmed'), value: r.emailVerifiedAt ? onDay(r.emailVerifiedAt) : tr('No') },
    { icon: PhoneIcon, label: tr('Mobile confirmed'), value: r.phoneVerifiedAt ? onDay(r.phoneVerifiedAt) : tr('No') },
  ]
  return (
    <div className="grid gap-5">
      <Facts title={tr('Registration')} facts={facts} />
      <Facts
        title={tr('Sign-in')}
        facts={[
          { icon: ShieldCheckIcon, label: tr('Two-step verification'), value: account.twoStep ? tr('On') : tr('Off') },
          { icon: KeyRoundIcon, label: tr('Connected providers'), value: account.providers.map((p) => methodName(p.provider)).join(', ') || tr('None') },
          {
            icon: CheckCircle2Icon,
            label: tr('Accepted'),
            value: account.consents.map((c) => tr('{value} {version} on {day}', { value: c.document === 'terms' ? tr('Terms') : tr('Privacy policy'), version: c.version, day: onDay(c.acceptedAt) })).join('; '),
          },
        ]}
      />
      <SignInHelp account={account} />
      <SupportView account={account} />
    </div>
  )
}

function Account({ account }: { account: UserDetail }) {
  const navigate = useNavigate()
  const [address] = useSearchParams()
  const current = tabs.some((t) => t.id === address.get('tab')) ? address.get('tab')! : 'details'
  const { user, manageable } = account
  const lists = useUserActions()
  const own = useAccountActions()
  const { run, busy } = useRunAction(userKey)
  const offered = manageable ? [...own, ...lists].filter((a) => rowsFor(a, [user]).length > 0) : []
  return (
    <>
      <PageHeader
        title={user.name}
        description={user.email ?? user.phone}
        back={back}
        actions={
          <>
            <UserBadge status={user.status} />
            {offered.map((a) => (
              <Button
                key={a.id}
                variant={a.destructive ? 'destructive' : 'outline'}
                size="sm"
                disabled={busy}
                onClick={async () => {
                  // A deleted user has no page to stay on.
                  if ((await run(a, [user])) && a.id === 'delete') navigate('/users')
                }}
              >
                {a.icon && <a.icon />}
                {tr(a.label)}
              </Button>
            ))}
          </>
        }
      />
      <Card className="gap-0 py-0">
        <TabLinks label={tr('User sections')} tabs={tabs} current={current} to={(id) => (id === 'details' ? `/users/${user.id}` : `/users/${user.id}?tab=${id}`)} />
        <CardContent className="max-w-3xl py-5">
          {current === 'details' && <Details account={account} />}
          {current === 'teams' && <Teams userId={user.id} />}
          {current === 'activity' && <Activity userId={user.id} />}
          {current === 'sessions' && <Sessions userId={user.id} />}
          {current === 'registration' && <Registration account={account} />}
        </CardContent>
      </Card>
    </>
  )
}

export default function UserPage() {
  const { id = '' } = useParams()
  const { data, error, refetch } = useQuery({ queryKey: [userKey, 'one', id], queryFn: () => usersApi.get(id) })
  if (!data) {
    return (
      <>
        <PageHeader title={tr('User')} back={back} />
        {error ? (
          <>
            <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
            <Link to="/users" className={buttonVariants({ variant: 'outline', className: 'justify-self-start' })}>{tr('See all users')}</Link>
          </>
        ) : (
          <Skeleton className="h-64" />
        )}
      </>
    )
  }
  return <Account key={data.user.id} account={data} />
}
