import { UserPlusIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { type TeamDetail, type TeamPerson, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { Avatar } from '@/components/app/avatar'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { calledBy, usePersonActions } from '@/features/teams/actions'
import { AddMemberDialog, ChangeRoleDialog, InviteDialog } from '@/features/teams/dialogs'
import { Standing, memberList, memberStatusOptions, useTeamRoles } from '@/features/teams/model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { onDay } from '@/lib/format'
import { tr } from '@/lib/i18n'

function columns(teamId: string) {
  return [
    {
      id: 'name',
      label: tr('Member'),
      sortable: true,
      always: true,
      cell: (p: TeamPerson) => (
        <span className="flex items-center gap-3">
          <Avatar name={calledBy(p)} url={p.avatarUrl} className="size-8 text-xs" />
          <span className="grid">
            <span className="flex flex-wrap items-center gap-2">
              {p.kind === 'member' ? (
                <Link to={`/teams/${teamId}/members/${p.id}`} className="font-medium hover:underline">{p.name}</Link>
              ) : (
                <span className="font-medium">{p.email}</span>
              )}
              {p.isYou && <Status tone="plain">{tr('You')}</Status>}
              {p.isOwner && <Status tone="info">{tr('Owner')}</Status>}
            </span>
            {p.kind === 'member' && <span className="font-normal text-muted-foreground">{p.email}</span>}
          </span>
        </span>
      ),
    },
    { id: 'role', label: tr('Role'), sortable: true, cell: (p: TeamPerson) => (p.roleName ? tr(p.roleName) : '—') },
    { id: 'status', label: tr('Status'), sortable: true, cell: (p: TeamPerson) => <Standing status={p.status} /> },
    {
      id: 'joinedAt',
      label: tr('Joined'),
      sortable: true,
      cell: (p: TeamPerson) => (p.joinedAt ? onDay(p.joinedAt) : p.expiresAt ? tr('Answer by {day}', { day: onDay(p.expiresAt) }) : '—'),
    },
  ]
}

function Members({ team }: { team: TeamDetail }) {
  const navigate = useNavigate()
  const roles = useTeamRoles(team.id, team.permissions.includes(teamMay.viewRoles))
  const [inviting, setInviting] = useState(false)
  const [adding, setAdding] = useState(false)
  const [changing, setChanging] = useState<TeamPerson | null>(null)
  const actions = usePersonActions(team, setChanging)
  const may = (permission: string) => team.permissions.includes(permission) && !team.isPersonal

  const list = defineList<TeamPerson>({
    key: memberList(team.id),
    fetch: (params) => teamsApi.members(team.id, params),
    id: (p) => p.id,
    name: calledBy,
    defaultSort: 'name',
    search: tr('Search by name or email'),
    empty: tr('No members yet'),
    columns: columns(team.id),
    filters: [
      { name: 'status', label: tr('Status'), options: memberStatusOptions },
      { name: 'roleId', label: tr('Role'), options: (roles.data?.items ?? []).map((r) => ({ value: r.id, label: r.name })) },
    ],
    actions: [
      {
        id: 'view',
        label: tr('View'),
        available: (p) => p.kind === 'member',
        run: ([p]) => navigate(`/teams/${team.id}/members/${p.id}`),
      },
      ...actions,
    ],
  })

  return (
    <ListPage
      above={<TeamNav team={team} current="members" />}
      title={tr('Members')}
      description={tr('Who is in {name}.', { name: team.name })}
      list={list}
      create={may(teamMay.invite) ? { label: tr('Invite member'), onClick: () => setInviting(true) } : undefined}
      actions={
        may(teamMay.addMembers) && (
          <Button variant="outline" onClick={() => setAdding(true)}>
            <UserPlusIcon />{tr('Add member')}</Button>
        )
      }
    >
      <InviteDialog team={team} open={inviting} onOpenChange={setInviting} />
      <AddMemberDialog team={team} open={adding} onOpenChange={setAdding} />
      <ChangeRoleDialog team={team} person={changing} onClose={() => setChanging(null)} />
    </ListPage>
  )
}

export default function MembersPage() {
  return <WithTeam needs={teamMay.viewMembers}>{(team) => <Members team={team} />}</WithTeam>
}
