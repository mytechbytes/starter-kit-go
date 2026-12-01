// The teams one belongs to: open one, work in another, make one.
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type Team, teamsApi } from '@/api'
import { feature, useFeature } from '@/auth/features'
import { may } from '@/auth/permissions'
import { useCan, useSession } from '@/auth/session'
import { Avatar } from '@/components/app/avatar'
import { FormDialog, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import { SettingsPanel } from '@/components/app/settings-layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { rowButton } from '@/features/settings/edit-value'
import { useMyTeams, useSwitchTeam, useTeamsChanged } from '@/features/teams/model'
import { MyInvitations } from '@/features/teams/my-invitations'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { cn } from '@/lib/utils'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

export const teamNameRule = z.string().trim().min(1, msg('Enter a team name.')).max(80, msg('Use at most 80 characters.'))
export const descriptionRule = z.string().trim().max(500, msg('Use at most 500 characters.'))

function Row({ team }: { team: Team }) {
  const { activeTeamId } = useSession()
  const switchTo = useSwitchTeam()
  const current = team.id === activeTeamId
  const about = [count(team.memberCount, 'member'), tr(team.roleName), team.description].filter(Boolean).join(' · ')
  return (
    <div role="group" aria-label={team.name} className="flex flex-wrap items-center gap-3 py-4">
      <Avatar name={team.name} url={team.logoUrl} className="size-10 rounded-lg" />
      <div className="grid min-w-0 flex-1 basis-56 gap-0.5">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="font-medium break-words">{team.name}</h3>
          {current && <Status tone="info">{tr('Current')}</Status>}
          {team.isPersonal && <Status tone="plain">{tr('Personal')}</Status>}
          {team.archivedAt && <Status tone="warn">{tr('Archived')}</Status>}
        </div>
        <p className="truncate text-muted-foreground">{about}</p>
      </div>
      {!current && !team.archivedAt && (
        <Button
          variant="ghost"
          aria-label={tr('Switch to {name}', { name: team.name })}
          onClick={async () => {
            if (await switchTo(team.id)) toast.success(tr('You are now in {name}.', { name: team.name }))
          }}
        >{tr('Switch')}</Button>
      )}
      <Link to={`/teams/${team.id}`} className={cn(buttonVariants({ variant: 'outline' }), rowButton)} aria-label={tr('Manage {name}', { name: team.name })}>{tr('Manage')}</Link>
    </div>
  )
}

export function TeamsSection() {
  const can = useCan()
  const mayCreate = useFeature(feature.teamCreation) && can(may.createTeams)
  const navigate = useNavigate()
  const changed = useTeamsChanged()
  const switchTo = useSwitchTeam()
  const { data: teams, error, refetch } = useMyTeams()
  const [creating, setCreating] = useState(false)
  return (
    <SettingsPanel title={tr('Teams')} note={tr('Groups of people who work together.')} plain>
      <MyInvitations />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !teams ? (
        <Skeleton className="h-48" />
      ) : (
        <div className="divide-y border-b">
          {teams.length === 0 && <p className="py-5 text-muted-foreground">{tr('You are not in a team yet.')}</p>}
          {/* Those put away come last. */}
          {[...teams].sort((a, b) => Number(Boolean(a.archivedAt)) - Number(Boolean(b.archivedAt))).map((team) => <Row key={team.id} team={team} />)}
        </div>
      )}
      {mayCreate && (
        <div className="grid py-5">
          <Button className="h-10 justify-self-start rounded-full px-5" onClick={() => setCreating(true)}>
            <PlusIcon />{tr('Create team')}</Button>
        </div>
      )}
      <FormDialog
        open={creating}
        onOpenChange={setCreating}
        title={tr('Create a team')}
        description={tr('You become its owner and can invite others.')}
        submitLabel={tr('Create')}
        schema={z.object({ name: teamNameRule, description: descriptionRule })}
        defaultValues={{ name: '', description: '' }}
        onSubmit={async (input) => {
          const made = await teamsApi.create(input)
          await switchTo(made.id)
          await changed()
          toast.success(tr('Created {name}.', { name: made.name }))
          navigate(`/teams/${made.id}`)
        }}
      >
        <TextField name="name" label={tr('Name')} autoComplete="off" />
        <TextField name="description" label={tr('Description')} autoComplete="off" />
      </FormDialog>
    </SettingsPanel>
  )
}
