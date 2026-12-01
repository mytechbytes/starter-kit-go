// Asking someone into a team, and changing what they do there.
import { teamsApi } from '@/api'
import type { TeamDetail, TeamPerson } from '@/api'
import { FormDialog, SelectField, TextField } from '@/components/app/form'
import { roleOptions, useSayWhenItFails, useTeamRoles, useTeamsChanged } from '@/features/teams/model'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const email = z.email(msg('Enter a valid email address.'))
const roleId = z.string().min(1, msg('Choose a role.'))
const days = [1, 3, 7, 14, 30]

interface Open {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** The roles to choose from, and the one to start with: the team's default if the person may give it. */
function useChoices(team: TeamDetail, open: boolean) {
  const roles = useTeamRoles(team.id, open)
  useSayWhenItFails(open, roles.error)
  const options = roleOptions(roles.data?.items ?? [])
  // Without the default, the role that can do least.
  const least = (roles.data?.items ?? []).filter((r) => r.assignable).sort((a, b) => a.permissions.length - b.permissions.length)[0]
  const start = options.some((o) => o.value === team.defaultRoleId) ? team.defaultRoleId : (least?.id ?? '')
  return { ready: roles.data !== undefined, options, start }
}

export function InviteDialog({ team, open, onOpenChange }: Open & { team: TeamDetail }) {
  const changed = useTeamsChanged()
  const { ready, options, start } = useChoices(team, open)
  const lengths = [...new Set([...days, team.invitationDays])].sort((a, b) => a - b)
  return (
    // The form takes its starting values when it opens, so it waits for the roles.
    <FormDialog
      open={open && ready}
      onOpenChange={onOpenChange}
      title={tr('Invite member')}
      description={tr('They get an email with a link to join {name}.', { name: team.name })}
      submitLabel={tr('Send invitation')}
      schema={z.object({ email, roleId, days: z.string() })}
      defaultValues={{ email: '', roleId: start, days: String(team.invitationDays) }}
      onSubmit={async (input) => {
        await teamsApi.invite(team.id, { email: input.email, roleId: input.roleId, expiresInDays: Number(input.days) })
        toast.success(tr('Invitation sent to {email}.', { email: input.email }))
        await changed()
      }}
    >
      <TextField name="email" label={tr('Email')} type="email" autoComplete="off" />
      <SelectField name="roleId" label={tr('Role')} options={options} />
      <SelectField
        name="days"
        label={tr('Time to answer')}
        options={lengths.map((n) => ({ value: String(n), label: n === 1 ? tr('1 day') : tr('{n} days', { n }) }))}
      />
    </FormDialog>
  )
}

export function AddMemberDialog({ team, open, onOpenChange }: Open & { team: TeamDetail }) {
  const changed = useTeamsChanged()
  const { ready, options, start } = useChoices(team, open)
  return (
    <FormDialog
      open={open && ready}
      onOpenChange={onOpenChange}
      title={tr('Add member')}
      description={tr('For someone who already has an account. They join at once and are told by email.')}
      submitLabel={tr('Add')}
      schema={z.object({ email, roleId })}
      defaultValues={{ email: '', roleId: start }}
      onSubmit={async (input) => {
        const added = await teamsApi.addMember(team.id, input)
        toast.success(tr('Added {name}.', { name: added.name }))
        await changed()
      }}
    >
      <TextField name="email" label={tr('Email')} type="email" autoComplete="off" />
      <SelectField name="roleId" label={tr('Role')} options={options} />
    </FormDialog>
  )
}

export function ChangeRoleDialog({ team, person, onClose }: { team: TeamDetail; person: TeamPerson | null; onClose: () => void }) {
  const changed = useTeamsChanged()
  const { ready, options } = useChoices(team, person !== null)
  const current = options.some((o) => o.value === person?.roleId) ? person!.roleId! : ''
  return (
    <FormDialog
      open={person !== null && ready}
      onOpenChange={(open) => !open && onClose()}
      title={tr('Change the role of {value}', { value: person?.name ?? '' })}
      schema={z.object({ roleId })}
      defaultValues={{ roleId: current }}
      onSubmit={async (input) => {
        await teamsApi.changeRole(team.id, person!.id, input.roleId)
        toast.success(tr('The role is changed.'))
        await changed()
      }}
    >
      <SelectField name="roleId" label={tr('Role')} options={options} />
    </FormDialog>
  )
}
