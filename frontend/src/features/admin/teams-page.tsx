// Every team of the platform, for its administrators.
import { EyeIcon } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'

import { type AdminTeam, allTeamsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { buttonVariants } from '@/components/ui/button'
import { TeamStanding, allTeamsKey, useTeamAdminActions } from '@/features/admin/team-actions'
import { onDay } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { added } from '@/core/modules'

/** What modules add to what is seen of a team. */
const facts = added('teamFacts')

const columns = [
  {
    id: 'name',
    label: msg('Team'),
    sortable: true,
    always: true,
    cell: (t: AdminTeam) => <Link to={`/admin/teams/${t.id}`} className="font-medium hover:underline">{t.name}</Link>,
  },
  {
    id: 'owner',
    label: msg('Owner'),
    cell: (t: AdminTeam) => (
      <span className="grid">
        {t.ownerName}
        <span className="text-muted-foreground">{t.ownerEmail}</span>
      </span>
    ),
  },
  { id: 'members', label: msg('Members'), sortable: true, cell: (t: AdminTeam) => t.memberCount },
  ...facts.map((fact) => ({ id: fact.id, label: fact.label, cell: (t: AdminTeam) => fact.cell(t), module: fact.module })),
  { id: 'status', label: msg('Status'), cell: (t: AdminTeam) => <TeamStanding team={t} /> },
  { id: 'createdAt', label: msg('Made'), sortable: true, cell: (t: AdminTeam) => onDay(t.createdAt) },
]

export default function TeamsPage() {
  const navigate = useNavigate()
  const actions = useTeamAdminActions()
  const can = useCan()
  const list = defineList<AdminTeam>({
    key: allTeamsKey,
    fetch: allTeamsApi.list,
    id: (t) => t.id,
    name: (t) => t.name,
    defaultSort: 'name',
    search: tr('Search by team or owner'),
    empty: tr('No teams yet'),
    columns,
    filters: [{ name: 'status', label: tr('Status'), options: [{ value: 'active', label: tr('Active') }, { value: 'archived', label: tr('Archived') }] }],
    actions: [{ id: 'open', label: tr('View'), icon: EyeIcon, run: ([t]) => navigate(`/admin/teams/${t.id}`) }, ...actions],
  })
  return (
    <ListPage
      title={tr('Teams')}
      description={tr('Every team on the platform.')}
      actions={can(may.restoreTeams) && <Link to="/admin/teams/deleted" className={buttonVariants({ variant: 'outline' })}>{tr('Deleted teams')}</Link>}
      list={list}
    />
  )
}
