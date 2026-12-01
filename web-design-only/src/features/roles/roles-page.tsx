import { useQueryClient } from '@tanstack/react-query'
import { EyeIcon, KeyRoundIcon, PencilIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type Role, rolesApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { useCan } from '@/auth/session'
import { RoleFields, roleKey, roleRules } from '@/features/roles/model'
import { count } from '@/lib/format'
import { toast } from '@/lib/toast'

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
    search: 'Search roles',
    empty: 'No roles yet',
    columns: [
      { id: 'name', label: 'Role', sortable: true, always: true, cell: (r) => <Link to={`/roles/${r.id}`} className="font-medium hover:underline">{r.name}</Link> },
      { id: 'description', label: 'Description', cell: (r) => <span className="whitespace-normal">{r.description || '—'}</span> },
      { id: 'userCount', label: 'Users', sortable: true, cell: (r) => r.userCount },
      { id: 'permissions', label: 'Access', cell: (r) => count(r.permissions.length, 'permission') },
      { id: 'system', label: 'Type', cell: (r) => <Status tone={r.system ? 'info' : 'plain'}>{r.system ? 'Built-in' : 'Custom'}</Status> },
    ],
    actions: [
      {
        id: 'open',
        label: can('roles.update') ? 'Edit' : 'View',
        icon: can('roles.update') ? PencilIcon : EyeIcon,
        run: ([r]) => navigate(`/roles/${r.id}`),
      },
      ...(can('roles.delete')
        ? [{
            id: 'delete',
            label: 'Delete',
            icon: Trash2Icon,
            destructive: true,
            available: (r: Role) => !r.system,
            confirm: ([r]: Role[]) => ({ title: `Delete the role ${r.name}?`, description: 'A role that users still have cannot be deleted.', action: 'Delete' }),
            run: ([r]: Role[]) => rolesApi.remove(r.id),
            done: ([r]: Role[]) => `Deleted the role ${r.name}.`,
          }]
        : []),
    ],
  })

  return (
    <ListPage
      title="Roles"
      description="A role is a set of permissions. Each user has one."
      list={list}
      create={can('roles.create') ? { label: 'Add role', onClick: () => setAdding(true) } : undefined}
      actions={
        <Link to="/roles/permissions" className={buttonVariants({ variant: 'outline' })}>
          <KeyRoundIcon />
          Permission mapping
        </Link>
      }
    >
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title="Add role"
        description="It starts with no permissions."
        submitLabel="Add"
        schema={roleRules}
        defaultValues={{ name: '', description: '' }}
        onSubmit={async (input) => {
          await rolesApi.create(input)
          toast.success(`Added the role ${input.name}.`)
          await client.invalidateQueries({ queryKey: [roleKey] })
        }}
      >
        <RoleFields />
      </FormDialog>
    </ListPage>
  )
}
