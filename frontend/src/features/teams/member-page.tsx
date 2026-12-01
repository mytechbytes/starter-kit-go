// One member of a team.
import { useQuery } from '@tanstack/react-query'
import { CalendarIcon, ClockIcon, MailIcon, ShieldCheckIcon, UserPlusIcon } from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'

import { type TeamDetail, type TeamPerson, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { rowsFor, useRunAction } from '@/components/app/actions'
import { Avatar } from '@/components/app/avatar'
import { Facts, Part } from '@/components/app/details'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { usePersonActions } from '@/features/teams/actions'
import { ChangeRoleDialog } from '@/features/teams/dialogs'
import { Standing, memberList, teamsKey, useTeamRoles } from '@/features/teams/model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { messageOf, onDay, when } from '@/lib/format'
import { tr } from '@/lib/i18n'

/** What the member's role lets them do here. */
function Role({ team, person }: { team: TeamDetail; person: TeamPerson }) {
  const roles = useTeamRoles(team.id, team.permissions.includes(teamMay.viewRoles))
  const role = roles.data?.items.find((r) => r.id === person.roleId)
  if (!role) return null
  const labels = (roles.data?.permissions ?? []).filter((p) => role.permissions.includes(p.permission))
  return (
    <Part title={tr('What {name} may do', { name: tr(role.name) })}>
      {role.description && <p className="text-muted-foreground">{tr(role.description)}</p>}
      <ul className="divide-y border-b">
        {labels.map((p) => <li key={p.permission} className="py-2">{tr(p.label)}</li>)}
      </ul>
    </Part>
  )
}

function Member({ team, memberId }: { team: TeamDetail; memberId: string }) {
  const navigate = useNavigate()
  const { data: person, error, refetch } = useQuery({
    queryKey: [...teamsKey, team.id, 'member', memberId],
    queryFn: () => teamsApi.member(team.id, memberId),
  })
  const [changing, setChanging] = useState<TeamPerson | null>(null)
  const actions = usePersonActions(team, setChanging)
  const { run, busy } = useRunAction(memberList(team.id))
  const back = { to: `/teams/${team.id}/members`, label: tr('Members') }

  if (!person) {
    return (
      <>
        <PageHeader title={tr('Member')} back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  const offered = actions.filter((a) => rowsFor(a, [person]).length > 0)
  return (
    <>
      <TeamNav team={team} current="members" />
      <PageHeader
        title={person.name}
        description={tr('In {name}', { name: team.name })}
        back={back}
        actions={offered.map((action) => (
          <Button
            key={action.id}
            variant={action.destructive ? 'destructive' : 'outline'}
            disabled={busy}
            onClick={async () => {
              // Someone removed has no page here any more.
              if ((await run(action, [person])) && action.id === 'remove') navigate(back.to, { replace: true })
            }}
          >
            {action.icon && <action.icon />}
            {tr(action.label)}
          </Button>
        ))}
      />
      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <Card>
          <CardContent className="grid gap-5">
            <div className="flex items-center gap-3">
              <Avatar name={person.name} url={person.avatarUrl} className="size-16 rounded-2xl text-xl" />
              <div className="flex flex-wrap items-center gap-2">
                <Standing status={person.status} />
                {person.isOwner && <Status tone="info">{tr('Owner')}</Status>}
                {person.isYou && <Status tone="plain">{tr('You')}</Status>}
              </div>
            </div>
            <Facts
              title={tr('Membership')}
              facts={[
                { icon: MailIcon, label: tr('Email'), value: person.email },
                { icon: ShieldCheckIcon, label: tr('Role'), value: tr(person.roleName) },
                { icon: CalendarIcon, label: tr('Joined'), value: person.joinedAt && onDay(person.joinedAt) },
                { icon: UserPlusIcon, label: tr('Added by'), value: person.addedBy },
                { icon: ClockIcon, label: tr('Last active'), value: person.lastActiveAt && when(person.lastActiveAt) },
                ...(person.suspendedAt ? [{ icon: CalendarIcon, label: tr('Suspended'), value: onDay(person.suspendedAt) }] : []),
                ...(person.removedAt ? [{ icon: CalendarIcon, label: tr('Removed'), value: onDay(person.removedAt) }] : []),
              ]}
            />
          </CardContent>
        </Card>
        <Card>
          <CardContent>
            <Role team={team} person={person} />
          </CardContent>
        </Card>
      </div>
      <ChangeRoleDialog team={team} person={changing} onClose={() => setChanging(null)} />
    </>
  )
}

export default function MemberPage() {
  const { memberId = '' } = useParams()
  return <WithTeam needs={teamMay.viewMembers}>{(team) => <Member key={memberId} team={team} memberId={memberId} />}</WithTeam>
}
