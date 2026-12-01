import { useQueryClient } from '@tanstack/react-query'
import { EyeIcon, PencilIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { type User, usersApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { useCan, useSession } from '@/auth/session'
import { buttonVariants } from '@/components/ui/button'
import { useUserActions } from '@/features/users/actions'
import { NewUserFields, UserBadge, newUserRules, statusOptions, useRoles, userKey } from '@/features/users/model'
import { initials, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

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
    search: tr('Search by name, email or number'),
    empty: tr('No users yet'),
    columns: userColumns,
    filters: [
      ...(options.length ? [{ name: 'role', label: tr('Role'), options }] : []),
      { name: 'status', label: tr('Status'), options: statusOptions },
    ],
    selectable: (u) => u.id !== me.id,
    actions: [
      {
        id: 'open',
        label: can(may.updateUsers) ? tr('Edit') : tr('View'),
        icon: can(may.updateUsers) ? PencilIcon : EyeIcon,
        run: ([u]) => navigate(`/users/${u.id}`),
      },
      ...actions,
    ],
  })

  return (
    <ListPage
      title={tr('Users')}
      description={tr('People who can sign in.')}
      list={list}
      create={can(may.createUsers) ? { label: tr('Add user'), onClick: () => setAdding(true) } : undefined}
      actions={can(may.deleteUsers) && <Link to="/users/deleted" className={buttonVariants({ variant: 'outline' })}>{tr('Deleted accounts')}</Link>}
    >
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add user')}
        description={tr('They are emailed an invitation to choose their password.')}
        submitLabel={tr('Add')}
        schema={newUserRules}
        defaultValues={{ name: '', email: '', roleId: '' }}
        onSubmit={async (input) => {
          await usersApi.create(input)
          toast.success(tr('Invited {name}.', { name: input.name }))
          await client.invalidateQueries({ queryKey: [userKey] })
        }}
      >
        <NewUserFields />
      </FormDialog>
    </ListPage>
  )
}

const userColumns = [
  {
    id: 'name',
    label: msg('User'),
    sortable: true,
    always: true,
    cell: (u: User) => (
      <span className="flex items-center gap-3">
        <span aria-hidden className="grid size-8 shrink-0 place-items-center rounded-full bg-primary-soft text-xs font-semibold text-primary-strong">
          {initials(u.name)}
        </span>
        <span className="grid">
          <Link to={`/users/${u.id}`} className="font-medium hover:underline">{u.name}</Link>
          <span className="font-normal text-muted-foreground">{u.email ?? u.phone}</span>
        </span>
      </span>
    ),
  },
  { id: 'roleName', label: msg('Role'), sortable: true, cell: (u: User) => tr(u.roleName) },
  { id: 'status', label: msg('Status'), sortable: true, cell: (u: User) => <UserBadge status={u.status} /> },
  { id: 'lastActiveAt', label: msg('Last active'), sortable: true, cell: (u: User) => when(u.lastActiveAt) },
  { id: 'createdAt', label: msg('Joined'), sortable: true, cell: (u: User) => when(u.createdAt) },
]
