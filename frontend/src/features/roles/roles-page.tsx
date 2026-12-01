import { useQueryClient } from '@tanstack/react-query'
import { EyeIcon, KeyRoundIcon, PencilIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { type Role, rolesApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { useCan } from '@/auth/session'
import { NewRoleFields, emptyRole, newRoleRules, roleKey, scopeNames, scopeOptions } from '@/features/roles/model'
import { count } from '@/lib/format'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

export default function RolesPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const can = useCan()
  const [adding, setAdding] = useState(false)

  const list = defineList<Role>({
    key: roleKey,
    fetch: rolesApi.list,
    id: (r) => r.id,
    name: (r) => r.name,
    defaultSort: 'name',
    search: tr('Search roles'),
    empty: tr('No roles yet'),
    columns: [
      { id: 'name', label: tr('Role'), sortable: true, always: true, cell: (r) => <Link to={`/roles/${r.id}`} className="font-medium hover:underline">{r.system ? tr(r.name) : r.name}</Link> },
      { id: 'description', label: tr('Description'), cell: (r) => <span className="whitespace-normal">{(r.system ? tr(r.description) : r.description) || '—'}</span> },
      { id: 'scope', label: tr('Kind'), cell: (r) => tr(scopeNames[r.scope]) },
      { id: 'userCount', label: tr('Held by'), sortable: true, cell: (r) => count(r.userCount, r.scope === 'platform' ? 'user' : 'member') },
      { id: 'permissions', label: tr('Access'), cell: (r) => count(r.permissions.length, 'permission') },
      { id: 'system', label: tr('Type'), cell: (r) => <Status tone={r.system ? 'info' : 'plain'}>{r.system ? tr('Built-in') : tr('Custom')}</Status> },
    ],
    filters: [{ name: 'scope', label: tr('Kind'), options: scopeOptions }],
    actions: [
      {
        id: 'open',
        label: can(may.updateRoles) ? tr('Edit') : tr('View'),
        icon: can(may.updateRoles) ? PencilIcon : EyeIcon,
        run: ([r]) => navigate(`/roles/${r.id}`),
      },
      ...(can(may.deleteRoles)
        ? [{
            id: 'delete',
            label: tr('Delete'),
            icon: Trash2Icon,
            destructive: true,
            available: (r: Role) => !r.system,
            confirm: ([r]: Role[]) => ({ title: tr('Delete the role {name}?', { name: r.name }), description: tr('A role that anyone still has cannot be deleted.'), action: tr('Delete') }),
            run: ([r]: Role[]) => rolesApi.remove(r.id),
            done: ([r]: Role[]) => tr('Deleted the role {name}.', { name: r.name }),
          }]
        : []),
    ],
  })

  return (
    <ListPage
      title={tr('Roles')}
      description={tr('A role is a set of permissions. Each user has a platform role, and a team role in each team.')}
      list={list}
      create={can(may.createRoles) ? { label: tr('Add role'), onClick: () => setAdding(true) } : undefined}
      actions={
        can(may.viewPermissions) && (
          <Link to="/roles/permissions" className={buttonVariants({ variant: 'outline' })}>
            <KeyRoundIcon />{tr('Permission mapping')}</Link>
        )
      }
    >
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add role')}
        description={tr('It starts with no permissions.')}
        submitLabel={tr('Add')}
        schema={newRoleRules}
        defaultValues={emptyRole}
        onSubmit={async (input) => {
          await rolesApi.create(input)
          toast.success(tr('Added the role {name}.', { name: input.name }))
          await client.invalidateQueries({ queryKey: [roleKey] })
        }}
      >
        <NewRoleFields />
      </FormDialog>
    </ListPage>
  )
}
