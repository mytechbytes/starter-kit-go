// The roles members of a team may have: those every team shares, and the team's own.
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'

import { type TeamDetail, type TeamRole, type TeamRoles, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { confirm } from '@/components/app/confirm'
import { FormDialog, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { PermissionMatrix, UnsavedTicks, useTicks } from '@/components/app/permission-matrix'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useTeamRoles, useTeamsChanged } from '@/features/teams/model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({
  name: z.string().trim().min(1, msg('Enter a name.')).max(40, msg('Use at most 40 characters.')),
  description: z.string().trim().max(200, msg('Use at most 200 characters.')),
})

const title = (word: string) => word.charAt(0).toUpperCase() + word.slice(1)
/** Shared roles are the application's own, said in the reader's language; a team's own keep the name it gave them. */
const named = (role: TeamRole) => (role.isShared ? tr(role.name) : role.name)

function Roles({ team, data }: { team: TeamDetail; data: TeamRoles }) {
  const changed = useTeamsChanged()
  const roleOf = (id: string) => data.items.find((r) => r.id === id)
  const ticks = useTicks((roleId, key) => roleOf(roleId)?.permissions.includes(key) ?? false)
  const [saving, setSaving] = useState(false)
  const [editing, setEditing] = useState<TeamRole | 'new' | null>(null)
  const mayCreate = team.permissions.includes(teamMay.createRoles)

  const save = async () => {
    setSaving(true)
    const altered = data.items.filter((role) => data.permissions.some((p) => ticks.changed(role.id, p.permission)))
    const saved: string[] = []
    try {
      for (const role of altered) {
        await teamsApi.saveRole(team.id, role.id, {
          name: role.name,
          description: role.description,
          permissions: data.permissions.filter((p) => ticks.has(role.id, p.permission)).map((p) => p.permission),
        })
        saved.push(role.id)
      }
      toast.success(tr('Saved {count}.', { count: count(altered.length, 'role') }))
    } catch (error) {
      toast.error(messageOf(error))
    }
    await changed()
    ticks.saved(saved)
    setSaving(false)
  }

  const remove = async (role: TeamRole) => {
    const sure = await confirm({ title: tr('Delete {name}?', { name: role.name }), description: tr('This cannot be undone.'), action: tr('Delete'), destructive: true })
    if (!sure) return
    try {
      await teamsApi.removeRole(team.id, role.id)
      ticks.saved([role.id])
      toast.success(tr('Deleted {name}.', { name: role.name }))
    } catch (error) {
      toast.error(messageOf(error))
    }
    await changed()
  }

  const current = editing === 'new' ? null : editing
  return (
    <>
      <Card>
        <CardContent>
          <SettingsPanel title={tr('Roles')} note={tr('Shared roles are the same in every team. A team may add its own.')}>
            {data.items.map((role) => (
              <SettingRow
                key={role.id}
                title={named(role)}
                tag={<Status tone={role.isShared ? 'plain' : 'info'}>{role.isShared ? tr('Shared') : tr('This team')}</Status>}
                description={(role.isShared ? tr(role.description) : role.description) || tr('No description.')}
                value={count(role.memberCount, 'member')}
              >
                {role.editable && (
                  <Button variant="outline" size="icon" aria-label={tr('Rename {name}', { name: role.name })} onClick={() => setEditing(role)}>
                    <PencilIcon />
                  </Button>
                )}
                {role.deletable && (
                  <Button variant="ghost" size="icon" aria-label={tr('Delete {name}', { name: role.name })} onClick={() => void remove(role)}>
                    <Trash2Icon />
                  </Button>
                )}
              </SettingRow>
            ))}
          </SettingsPanel>
          {mayCreate && (
            <Button className="mt-5" onClick={() => setEditing('new')}>
              <PlusIcon />{tr('Add role')}</Button>
          )}
        </CardContent>
      </Card>
      <h2 className="text-lg font-semibold">{tr('What each role may do')}</h2>
      <PermissionMatrix
        roles={data.items.map((r) => ({ id: r.id, name: named(r), note: r.isLocked ? tr('Owner only') : r.editable ? undefined : tr('Fixed') }))}
        permissions={data.permissions.map((p) => ({ key: p.permission, label: p.label, group: title(p.module) }))}
        ticks={ticks}
        // Viewing the team comes with every role.
        editable={(roleId, key) =>
          Boolean(roleOf(roleId)?.editable) && key !== 'team:teams.team.read' && Boolean(data.permissions.find((p) => p.permission === key)?.grantable)
        }
        saving={saving}
      />
      <UnsavedTicks ticks={ticks} saving={saving} onSave={() => void save()} />
      <FormDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        title={current ? tr('Rename {name}', { name: current.name }) : tr('Add role')}
        description={current ? undefined : tr('Then tick what it may do.')}
        submitLabel={current ? tr('Save') : tr('Add')}
        schema={rules}
        defaultValues={{ name: current?.name ?? '', description: current?.description ?? '' }}
        onSubmit={async (input) => {
          if (current) await teamsApi.saveRole(team.id, current.id, { ...input, permissions: current.permissions })
          else await teamsApi.createRole(team.id, { ...input, permissions: [] })
          toast.success(current ? tr('The role is saved.') : tr('Added {name}.', { name: input.name }))
          await changed()
        }}
      >
        <TextField name="name" label={tr('Name')} autoComplete="off" />
        <TextField name="description" label={tr('Description')} autoComplete="off" />
      </FormDialog>
    </>
  )
}

function Page({ team }: { team: TeamDetail }) {
  const { data, error, refetch } = useTeamRoles(team.id)
  return (
    <>
      <TeamNav team={team} current="roles" />
      <PageHeader title={tr('Roles')} description={tr('What members of {name} may do.', { name: team.name })} />
      {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : !data ? <Skeleton className="h-96" /> : <Roles team={team} data={data} />}
    </>
  )
}

export default function TeamRolesPage() {
  return <WithTeam needs={teamMay.viewRoles}>{(team) => <Page team={team} />}</WithTeam>
}
