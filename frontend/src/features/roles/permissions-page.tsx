// Which role may do what: platform roles and what users hold, apart from team roles and what members hold.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { type Role, permissionsApi, rolesApi } from '@/api'
import { PageHeader, Problem } from '@/components/app/page'
import { PermissionMatrix, UnsavedTicks, useTicks } from '@/components/app/permission-matrix'
import { TabLinks } from '@/components/app/tabs'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { sessionKey, useCan, useSession } from '@/auth/session'
import { roleKey } from '@/features/roles/model'
import { reaches } from '@/features/users/model'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

const ownership = 'team:teams.ownership.update'
const tabs = [{ id: 'platform', label: msg('Platform roles') }, { id: 'team', label: msg('Team roles') }]

function Mapping({ scope }: { scope: Role['scope'] }) {
  const client = useQueryClient()
  const can = useCan()
  const { user: me, permissions: mine } = useSession()
  const roles = useQuery({ queryKey: [roleKey, 'all', scope], queryFn: () => rolesApi.all(scope) })
  const permissions = useQuery({ queryKey: ['permissions'], queryFn: permissionsApi.all })
  const ticks = useTicks((roleId, key) => roles.data?.find((r) => r.id === roleId)?.permissions.includes(key) ?? false)
  const [saving, setSaving] = useState(false)

  const error = roles.error ?? permissions.error
  if (!roles.data || !permissions.data) {
    return error ? <Problem retry={() => { void roles.refetch(); void permissions.refetch() }}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />
  }
  // A platform role holds what concerns the platform and oneself; a team role what concerns a team.
  const shown = permissions.data.filter((p) => (scope === 'team' ? p.scope === 'team' : p.scope !== 'team'))

  // A locked role never changes; nobody changes the role they hold; and nobody gives or takes what they lack on the
  // platform. The server holds to all of it.
  const editable = (roleId: string, key: string) => {
    const role = roles.data.find((r) => r.id === roleId)
    if (!role || !can(may.updateRoles) || role.locked || key === ownership) return false
    if (scope === 'team') return true
    return role.id !== me.roleId && reaches(mine, role) && (!key.startsWith('platform:') || mine.includes(key))
  }

  const save = async () => {
    setSaving(true)
    const changed = roles.data.filter((role) => shown.some((p) => ticks.changed(role.id, p.key)))
    const saved: string[] = []
    try {
      for (const role of changed) {
        await rolesApi.setPermissions(role.id, shown.filter((p) => ticks.has(role.id, p.key)).map((p) => p.key))
        saved.push(role.id)
      }
      toast.success(tr('Saved {count}.', { count: count(changed.length, 'role') }))
    } catch (failure) {
      toast.error(messageOf(failure))
    }
    await client.invalidateQueries({ queryKey: [roleKey] })
    ticks.saved(saved)
    // One's own access may be among what changed.
    await client.invalidateQueries({ queryKey: sessionKey })
    setSaving(false)
  }

  return (
    <>
      <PermissionMatrix
        roles={roles.data.map((r) => ({ id: r.id, name: r.name, note: r.locked ? tr('Fixed') : r.id === me.roleId ? tr('Yours') : undefined }))}
        permissions={shown}
        ticks={ticks}
        editable={editable}
        saving={saving}
      />
      {!can(may.updateRoles) && <p className="text-sm text-muted-foreground">{tr('You can look at the mapping, not change it.')}</p>}
      {scope === 'team' && can(may.updateRoles) && (
        <p className="text-sm text-muted-foreground">{tr('A change reaches every team at once. Some permissions bring others with them, which are ticked when you save.')}</p>
      )}
      <UnsavedTicks ticks={ticks} saving={saving} onSave={() => void save()} />
    </>
  )
}

export default function PermissionsPage() {
  const [address] = useSearchParams()
  const scope = address.get('scope') === 'team' ? 'team' : 'platform'
  return (
    <>
      <PageHeader title={tr('Permission mapping')} description={tr('Tick what each role may do, then save.')} back={{ to: '/roles', label: tr('Roles') }} />
      <Card className="gap-0 py-0">
        <TabLinks label={tr('Kinds of role')} tabs={tabs} current={scope} to={(id) => (id === 'team' ? '/roles/permissions?scope=team' : '/roles/permissions')} />
      </Card>
      {/* Ticks belong to the kind on screen. */}
      <Mapping key={scope} scope={scope} />
    </>
  )
}
