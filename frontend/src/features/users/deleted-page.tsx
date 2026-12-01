// Accounts that were deleted: bringing one back, or erasing what says whose it was.
import { useQueryClient } from '@tanstack/react-query'
import { ArrowLeftIcon, ArchiveRestoreIcon, EraserIcon } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { type DeletedUser, deletedUsersApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { userKey } from '@/features/users/model'
import { when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const deletedKey = 'deleted-users'

const columns = [
  {
    id: 'name',
    label: msg('User'),
    sortable: true,
    always: true,
    cell: (u: DeletedUser) => (
      <span className="grid">
        <span className="font-medium">{u.name}</span>
        <span className="font-normal text-muted-foreground">{u.email ?? u.phone}</span>
      </span>
    ),
  },
  { id: 'roleName', label: msg('Role'), cell: (u: DeletedUser) => tr(u.roleName) },
  { id: 'deletedAt', label: msg('Deleted'), sortable: true, cell: (u: DeletedUser) => when(u.deletedAt) },
]

export default function DeletedUsersPage() {
  const client = useQueryClient()
  const overview = useOverview()
  const [erasing, setErasing] = useState<DeletedUser | null>(null)
  /** Both lists change: an account leaves this one, and may join the other. */
  const changed = () => Promise.all([client.invalidateQueries({ queryKey: [deletedKey] }), client.invalidateQueries({ queryKey: [userKey] })])
  const list = defineList<DeletedUser>({
    key: deletedKey,
    fetch: deletedUsersApi.list,
    id: (u) => u.id,
    name: (u) => u.name,
    defaultSort: '-deletedAt',
    search: tr('Search by name, email or number'),
    empty: tr('No deleted accounts'),
    columns,
    actions: [
      {
        id: 'restore',
        label: tr('Restore'),
        icon: ArchiveRestoreIcon,
        available: (u) => u.restorable,
        confirm: ([u]) => ({
          title: tr('Restore {name}?', { name: u.name }),
          description: tr('Their teams are not brought back. Someone with an email address is invited to choose a new password; a suspended or deactivated account stays so.'),
          action: tr('Restore'),
        }),
        run: async ([u]) => {
          await deletedUsersApi.restore(u.id)
          await changed()
        },
        done: ([u]) => tr('Restored {name}.', { name: u.name }),
      },
      { id: 'erase', label: tr('Erase data'), icon: EraserIcon, destructive: true, run: ([u]) => setErasing(u) },
    ],
  })
  return (
    <ListPage
      above={
        <Link to="/users" className="inline-flex items-center gap-1 justify-self-start text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeftIcon className="size-3.5" aria-hidden />{tr('Users')}</Link>
      }
      title={tr('Deleted accounts')}
      description={tr('They cannot sign in. Their address and number are free for others.')}
      list={list}
    >
      {overview.data && (
        <FormDialog
          open={erasing !== null}
          onOpenChange={(open) => !open && setErasing(null)}
          title={tr('Erase the data of {name}?', { name: erasing?.name ?? '' })}
          description={tr('Their name, address, number and picture are removed for good. This cannot be undone. The audit log and invoices are kept.')}
          submitLabel={tr('Erase for good')}
          destructive
          schema={z.object({ currentPassword: proofRule(overview.data) })}
          defaultValues={{ currentPassword: '' }}
          onSubmit={async (input) => {
            await deletedUsersApi.erase(erasing!.id, input)
            toast.success(tr('The data is erased.'))
            await changed()
          }}
        >
          <ProofField overview={overview.data} />
        </FormDialog>
      )}
    </ListPage>
  )
}
