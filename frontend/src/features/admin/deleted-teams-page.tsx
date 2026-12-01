// Teams that were deleted: looking at them and bringing one back.
import { useQueryClient } from '@tanstack/react-query'
import { ArchiveRestoreIcon, ArrowLeftIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import { type DeletedTeam, deletedTeamsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { allTeamsKey } from '@/features/admin/team-actions'
import { when } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

const deletedKey = 'deleted-teams'

const columns = [
  {
    id: 'name',
    label: msg('Team'),
    sortable: true,
    always: true,
    cell: (t: DeletedTeam) => (
      <span className="grid">
        <span className="font-medium">{t.name}</span>
        <span className="font-normal text-muted-foreground">{t.restorable ? t.ownerName : tr('{name}: account deleted', { name: t.ownerName })}</span>
      </span>
    ),
  },
  { id: 'members', label: msg('Members'), cell: (t: DeletedTeam) => t.memberCount },
  { id: 'deletedAt', label: msg('Deleted'), sortable: true, cell: (t: DeletedTeam) => when(t.deletedAt) },
]

export default function DeletedTeamsPage() {
  const client = useQueryClient()
  const can = useCan()
  const list = defineList<DeletedTeam>({
    key: deletedKey,
    fetch: deletedTeamsApi.list,
    id: (t) => t.id,
    name: (t) => t.name,
    defaultSort: '-deletedAt',
    search: tr('Search by team or owner'),
    empty: tr('No deleted teams'),
    columns,
    actions: [
      {
        id: 'restore',
        label: tr('Restore'),
        icon: ArchiveRestoreIcon,
        available: (t) => t.restorable && can(may.restoreTeams),
        confirm: ([t]) => ({
          title: tr('Restore {name}?', { name: t.name }),
          description: tr('Its members and their roles come back with it. Its plan, logo and open invitations do not. The owner is told.'),
          action: tr('Restore'),
        }),
        run: async ([t]) => {
          await deletedTeamsApi.restore(t.id)
          await Promise.all([client.invalidateQueries({ queryKey: [deletedKey] }), client.invalidateQueries({ queryKey: [allTeamsKey] })])
        },
        done: ([t]) => tr('Restored {name}.', { name: t.name }),
      },
    ],
  })
  return (
    <ListPage
      above={
        <Link to="/admin/teams" className="inline-flex items-center gap-1 justify-self-start text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeftIcon className="size-3.5" aria-hidden />{tr('Teams')}</Link>
      }
      title={tr('Deleted teams')}
      description={tr('Nobody can see them. A team whose owner’s account is deleted can be restored once the account is.')}
      list={list}
    />
  )
}
