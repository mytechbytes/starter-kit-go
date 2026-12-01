// A team's own page: what it is called and how it looks, its settings, and what ends or hands on a team.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarIcon, CrownIcon, ShieldCheckIcon, UsersIcon } from 'lucide-react'
import { useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { type SecurityOverview, type TeamDetail, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { useSession } from '@/auth/session'
import { Avatar } from '@/components/app/avatar'
import { confirm } from '@/components/app/confirm'
import { Facts } from '@/components/app/details'
import { ColumnsForm, FormDialog, SelectField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { PictureField } from '@/components/app/picture-field'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { ModulePanels } from '@/components/app/module-places'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { RowButton } from '@/features/settings/edit-value'
import { roleOptions, teamsKey, useSayWhenItFails, useTeamRoles, useTeamsChanged } from '@/features/teams/model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { descriptionRule, teamNameRule } from '@/features/teams/teams-section'
import { messageOf, onDay } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({
  name: teamNameRule,
  description: descriptionRule,
  defaultRoleId: z.string(),
  invitationDays: z.string().refine((v) => /^\d+$/.test(v) && Number(v) >= 1 && Number(v) <= 30, msg('Choose from 1 to 30 days.')),
})

/** Keeps what a change answered, and reads the rest again. */
function useSaved() {
  const client = useQueryClient()
  const changed = useTeamsChanged()
  return async (team: TeamDetail) => {
    client.setQueryData([...teamsKey, team.id], team)
    await changed()
  }
}

function Details({ team }: { team: TeamDetail }) {
  const saved = useSaved()
  const roles = useTeamRoles(team.id, team.permissions.includes(teamMay.viewRoles))
  const choices = roleOptions(roles.data?.items ?? [])
  // The current default is shown even to someone who could not choose it.
  const current = roles.data?.items.find((r) => r.id === team.defaultRoleId)
  if (current && !choices.some((c) => c.value === current.id)) choices.push({ value: current.id, label: current.name })
  if (roles.error) return <Problem retry={() => void roles.refetch()}>{messageOf(roles.error)}</Problem>
  return (
    <section aria-label={tr('Details')} className="grid gap-5">
      <h2 className="text-lg font-semibold">{tr('Details')}</h2>
      <PictureField
        name={team.name}
        url={team.logoUrl}
        kind="logo"
        upload={async (file) => saved(await teamsApi.uploadLogo(team.id, file))}
        remove={async () => saved(await teamsApi.removeLogo(team.id))}
      />
      {roles.data && (
        <ColumnsForm
          // A change made elsewhere on the page starts the form again.
          key={`${team.name} ${team.description} ${team.defaultRoleId} ${team.invitationDays}`}
          schema={rules}
          defaultValues={{
            name: team.name,
            description: team.description ?? '',
            defaultRoleId: team.defaultRoleId,
            invitationDays: String(team.invitationDays),
          }}
          onSubmit={async (input) => {
            await saved(await teamsApi.save(team.id, { ...input, invitationDays: Number(input.invitationDays) }))
            toast.success(tr('The team is saved.'))
          }}
        >
          <div className="sm:col-span-6"><TextField name="name" label={tr('Team name')} /></div>
          <div className="sm:col-span-6"><TextField name="description" label={tr('Description')} /></div>
          {!team.isPersonal && (
            <>
              <div className="sm:col-span-3">
                <SelectField name="defaultRoleId" label={tr('Default role')} options={choices} description={tr('Offered when someone is invited.')} />
              </div>
              <div className="sm:col-span-3">
                <TextField name="invitationDays" label={tr('Days to answer an invitation')} type="number" min={1} max={30} />
              </div>
            </>
          )}
        </ColumnsForm>
      )}
    </section>
  )
}

/** The same, for those who may only look. */
function Summary({ team }: { team: TeamDetail }) {
  return (
    <section aria-label={tr('Details')} className="grid content-start gap-4">
      <Avatar name={team.name} url={team.logoUrl} className="size-20 rounded-2xl text-2xl" />
      <p className="text-muted-foreground">{team.description ?? tr('No description yet.')}</p>
      <p className="text-sm text-muted-foreground">
        {team.archivedAt ? tr('Nothing in an archived team can be changed.') : tr('Your role in this team does not include changing it.')}
      </p>
    </section>
  )
}

function Transfer({ team, overview }: { team: TeamDetail; overview: SecurityOverview }) {
  const saved = useSaved()
  const [open, setOpen] = useState(false)
  const members = useQuery({
    queryKey: [...teamsKey, team.id, 'heirs'],
    queryFn: () => teamsApi.members(team.id, { page: 1, pageSize: 100, sort: 'name', search: '', filters: { status: 'active' } }),
    enabled: open,
  })
  useSayWhenItFails(open, members.error)
  const heirs = (members.data?.items ?? []).filter((p) => !p.isYou && p.kind === 'member')
  return (
    <SettingRow title={tr('Hand the team on')} description={tr('Another member becomes the owner. You stay, with a lesser role.')}>
      <RowButton onClick={() => setOpen(true)}>{tr('Transfer ownership')}</RowButton>
      <FormDialog
        open={open && members.data !== undefined}
        onOpenChange={setOpen}
        title={tr('Transfer ownership')}
        description={heirs.length ? tr('Only the new owner can hand it back.') : tr('There is no other active member to give it to.')}
        submitLabel={tr('Transfer')}
        destructive
        schema={z.object({ memberId: z.string().min(1, msg('Choose a member.')), currentPassword: proofRule(overview) })}
        defaultValues={{ memberId: '', currentPassword: '' }}
        onSubmit={async (input) => {
          await saved(await teamsApi.transfer(team.id, input))
          toast.success(tr('The team has a new owner.'))
        }}
      >
        <SelectField name="memberId" label={tr('New owner')} options={heirs.map((p) => ({ value: p.id, label: `${p.name} (${p.email ?? tr('no email')})` }))} />
        <ProofField overview={overview} />
      </FormDialog>
    </SettingRow>
  )
}

function Delete({ team, overview }: { team: TeamDetail; overview: SecurityOverview }) {
  const client = useQueryClient()
  const changed = useTeamsChanged()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  return (
    <SettingRow title={tr('Delete team')} description={tr('Removes the team, its members and invitations, for everyone. This cannot be undone.')}>
      <Button variant="destructive" className="h-10 rounded-full px-5" onClick={() => setOpen(true)}>{tr('Delete team')}</Button>
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title={tr('Delete {name} for good?', { name: team.name })}
        description={tr('Confirm it is you. This cannot be undone.')}
        submitLabel={tr('Delete for good')}
        destructive
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          await teamsApi.remove(team.id, input)
          // Away first: reading the team again would only report that it is gone.
          navigate('/settings/teams', { replace: true })
          client.removeQueries({ queryKey: [...teamsKey, team.id] })
          await changed()
          toast.success(tr('Deleted {name}.', { name: team.name }))
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </SettingRow>
  )
}

function Ending({ team }: { team: TeamDetail }) {
  const saved = useSaved()
  const client = useQueryClient()
  const changed = useTeamsChanged()
  const navigate = useNavigate()
  const overview = useOverview()
  const may = (permission: string) => team.permissions.includes(permission)

  const transfer = !team.isPersonal && team.isOwner && may(teamMay.transfer)
  const leave = !team.isPersonal && !team.isOwner
  const remove = !team.isPersonal && may(teamMay.remove)
  if (!transfer && !leave && !remove) return null

  const act = async (work: () => Promise<unknown>) => {
    try {
      await work()
    } catch (error) {
      toast.error(messageOf(error))
      await changed()
    }
  }
  return (
    <SettingsPanel title={tr('Ownership and removal')}>
      {overview.error && <Problem retry={() => void overview.refetch()}>{messageOf(overview.error)}</Problem>}
      {transfer && overview.data && <Transfer team={team} overview={overview.data} />}
      {leave && (
        <SettingRow title={tr('Leave team')} description={tr('You lose access. Someone has to invite you to come back.')}>
          <RowButton
            onClick={async () => {
              const sure = await confirm({ title: tr('Leave {name}?', { name: team.name }), description: tr('You lose access to it at once.'), action: tr('Leave'), destructive: true })
              if (!sure) return
              await act(async () => {
                await teamsApi.leave(team.id)
                navigate('/settings/teams', { replace: true })
                client.removeQueries({ queryKey: [...teamsKey, team.id] })
                await changed()
                toast.success(tr('You left {name}.', { name: team.name }))
              })
            }}
          >{tr('Leave team')}</RowButton>
        </SettingRow>
      )}
      {remove && !team.archivedAt && (
        <SettingRow title={tr('Archive team')} description={tr('Puts it away. Members can still look, nobody can change anything, and you can restore it.')}>
          <RowButton
            onClick={async () => {
              const sure = await confirm({ title: tr('Archive {name}?', { name: team.name }), description: tr('Invitations cannot be accepted while it is archived.'), action: tr('Archive') })
              if (!sure) return
              await act(async () => {
                await saved(await teamsApi.archive(team.id))
                toast.success(tr('Archived {name}.', { name: team.name }))
              })
            }}
          >{tr('Archive')}</RowButton>
        </SettingRow>
      )}
      {remove && team.archivedAt && (
        <SettingRow title={tr('Restore team')} description={tr('Brings it back into use.')}>
          <RowButton
            onClick={() =>
              void act(async () => {
                await saved(await teamsApi.restore(team.id))
                toast.success(tr('Restored {name}.', { name: team.name }))
              })
            }
          >{tr('Restore')}</RowButton>
        </SettingRow>
      )}
      {remove && overview.data && <Delete team={team} overview={overview.data} />}
    </SettingsPanel>
  )
}

function Overview({ team }: { team: TeamDetail }) {
  const { activeTeamId } = useSession()
  return (
    <>
      <TeamNav team={team} current="overview" />
      <PageHeader
        title={team.name}
        description={team.isPersonal ? tr('Your personal team.') : tr('Team')}
        actions={
          <>
            {team.id === activeTeamId && <Status tone="info">{tr('Current team')}</Status>}
            {team.archivedAt && <Status tone="warn">{tr('Archived')}</Status>}
          </>
        }
      />
      <ModulePanels place="team" teamId={team.id} />
      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card>
          <CardContent className="grid gap-10">
            {team.permissions.includes(teamMay.update) ? <Details team={team} /> : <Summary team={team} />}
            <Ending team={team} />
          </CardContent>
        </Card>
        <Card>
          <CardContent>
            <Facts
              title={tr('About')}
              facts={[
                { icon: CrownIcon, label: tr('Owner'), value: team.isOwner ? tr('{name} (you)', { name: team.ownerName }) : team.ownerName },
                { icon: ShieldCheckIcon, label: tr('Your role'), value: tr(team.roleName) },
                { icon: UsersIcon, label: tr('Members'), value: String(team.memberCount) },
                { icon: CalendarIcon, label: tr('Created'), value: onDay(team.createdAt) },
              ]}
            />
          </CardContent>
        </Card>
      </div>
    </>
  )
}

export default function TeamPage() {
  return <WithTeam>{(team) => <Overview team={team} />}</WithTeam>
}
