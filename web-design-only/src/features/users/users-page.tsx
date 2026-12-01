import { useQueryClient } from '@tanstack/react-query'
import { EyeIcon, PencilIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type User, usersApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { useCan, useSession } from '@/auth/session'
import { useUserActions } from '@/features/users/actions'
import { UserBadge, UserFields, statusOptions, useRoles, userKey, userRules } from '@/features/users/model'
import { initials, when } from '@/lib/format'
import { toast } from '@/lib/toast'

export default function UsersPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const can = useCan()
  const { user: me } = useSession()
  const actions = useUserActions()
  const { options } = useRoles()
  const [adding, setAdding] = useState(false)

  const list = defineList<User>({
    key: userKey,
    fetch: usersApi.list,
    id: (u) => u.id,
    name: (u) => u.name,
    defaultSort: 'name',
    search: 'Search by name or email',
    empty: 'No users yet',
    columns: userColumns,
    filters: [
      { name: 'role', label: 'Role', options },
      { name: 'status', label: 'Status', options: statusOptions },
    ],
    selectable: (u) => u.id !== me.id,
    actions: [
      {
        id: 'open',
        label: can('users.update') ? 'Edit' : 'View',
        icon: can('users.update') ? PencilIcon : EyeIcon,
        run: ([u]) => navigate(`/users/${u.id}`),
      },
      ...actions,
    ],
  })

  return (
    <ListPage
      title="Users"
      description="People who can sign in."
      list={list}
      create={can('users.create') ? { label: 'Add user', onClick: () => setAdding(true) } : undefined}
    >
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title="Add user"
        description="They are sent an invitation."
        submitLabel="Add"
        schema={userRules}
        defaultValues={{ name: '', email: '', roleId: 'viewer' }}
        onSubmit={async (input) => {
          await usersApi.create(input)
          toast.success(`Invited ${input.name}.`)
          await client.invalidateQueries({ queryKey: [userKey] })
        }}
      >
        <UserFields />
      </FormDialog>
    </ListPage>
  )
}

const userColumns = [
  {
    id: 'name',
    label: 'User',
    sortable: true,
    always: true,
    cell: (u: User) => (
      <span className="flex items-center gap-3">
        <span aria-hidden className="grid size-8 shrink-0 place-items-center rounded-full bg-primary-soft text-xs font-semibold text-primary-strong">
          {initials(u.name)}
        </span>
        <span className="grid">
          <Link to={`/users/${u.id}`} className="font-medium hover:underline">{u.name}</Link>
          <span className="font-normal text-muted-foreground">{u.email}</span>
        </span>
      </span>
    ),
  },
  { id: 'roleName', label: 'Role', sortable: true, cell: (u: User) => u.roleName },
  { id: 'status', label: 'Status', sortable: true, cell: (u: User) => <UserBadge status={u.status} /> },
  { id: 'lastActiveAt', label: 'Last active', sortable: true, cell: (u: User) => when(u.lastActiveAt) },
  { id: 'createdAt', label: 'Joined', sortable: true, cell: (u: User) => when(u.createdAt) },
]
