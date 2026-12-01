// The members of the current team, in brief, within the settings.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { type TeamDetail, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { useSession } from '@/auth/session'
import { Avatar } from '@/components/app/avatar'
import { Problem } from '@/components/app/page'
import { SettingsPanel } from '@/components/app/settings-layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { rowButton } from '@/features/settings/edit-value'
import { calledBy } from '@/features/teams/actions'
import { InviteDialog } from '@/features/teams/dialogs'
import { Standing, teamsKey, useTeam } from '@/features/teams/model'
import { count, messageOf } from '@/lib/format'
import { cn } from '@/lib/utils'
import { tr, trx } from '@/lib/i18n'

const SHOWN = 8

function Members({ team }: { team: TeamDetail }) {
  const [inviting, setInviting] = useState(false)
  const { data, error, refetch } = useQuery({
    queryKey: [...teamsKey, team.id, 'brief'],
    queryFn: () => teamsApi.members(team.id, { page: 1, pageSize: SHOWN, sort: 'name', search: '', filters: {} }),
  })
  const mayInvite = team.permissions.includes(teamMay.invite) && !team.isPersonal
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data) return <Skeleton className="h-48" />
  return (
    <>
      <div className="divide-y border-b">
        {data.items.map((person) => (
          <div key={person.id} role="group" aria-label={calledBy(person)} className="flex flex-wrap items-center gap-3 py-4">
            <Avatar name={calledBy(person)} url={person.avatarUrl} className="size-10" />
            <div className="grid min-w-0 flex-1 basis-48">
              <h3 className="truncate font-medium">{calledBy(person)}</h3>
              {person.name && <p className="truncate text-muted-foreground">{person.email}</p>}
            </div>
            {person.status !== 'active' && <Standing status={person.status} />}
            <span className="text-muted-foreground">{tr(person.roleName)}</span>
            {person.kind === 'member' && (
              <Link
                to={`/teams/${team.id}/members/${person.id}`}
                className={cn(buttonVariants({ variant: 'outline' }), rowButton)}
                aria-label={tr('View {value}', { value: calledBy(person) })}
              >{tr('View')}</Link>
            )}
          </div>
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-3 py-5">
        {mayInvite && (
          <Button className="h-10 rounded-full px-5" onClick={() => setInviting(true)}>
            <PlusIcon />{tr('Invite member')}</Button>
        )}
        <Link to={`/teams/${team.id}/members`} className="text-sm font-medium text-primary-strong hover:underline">
          {data.total > SHOWN ? tr('All {count}', { count: count(data.total, 'person', 'people') }) : tr('Manage members')} →
        </Link>
      </div>
      <InviteDialog team={team} open={inviting} onOpenChange={setInviting} />
    </>
  )
}

function OfTeam({ teamId }: { teamId: string }) {
  const { data: team, error, refetch } = useTeam(teamId)
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!team) return <Skeleton className="h-48" />
  if (!team.permissions.includes(teamMay.viewMembers)) {
    return <p className="py-5 text-muted-foreground">{tr('Your role in {name} does not include seeing its members.', { name: team.name })}</p>
  }
  return (
    <>
      <p className="text-muted-foreground">
        {team.isPersonal ? tr('Your personal team is for you alone. Switch to another team, or create one, to work with others.') : tr('In {name}.', { name: team.name })}
      </p>
      <Members team={team} />
    </>
  )
}

export function TeamMembersSection() {
  const { activeTeamId } = useSession()
  return (
    <SettingsPanel title={tr('Team members')} note={tr('Who is in your current team, and what each may do in it.')} plain>
      {activeTeamId ? (
        <OfTeam key={activeTeamId} teamId={activeTeamId} />
      ) : (
        <p className="text-muted-foreground">
          {trx('You are not in a team yet. {link}.', { link: <Link to="/settings/teams" className="font-medium text-primary-strong hover:underline">{tr('Create one')}</Link> })}
        </p>
      )}
    </SettingsPanel>
  )
}
