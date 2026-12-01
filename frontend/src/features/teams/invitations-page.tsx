// Every invitation the team has sent, and what became of it.
import { MailIcon, XIcon } from 'lucide-react'
import { useState } from 'react'

import { type TeamDetail, type TeamInvitation, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { InviteDialog } from '@/features/teams/dialogs'
import { Standing, invitationList, invitationStatusOptions, useTeamsChanged } from '@/features/teams/model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { count, onDay, when } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

const columns = [
  { id: 'email', label: msg('Email'), sortable: true, always: true, cell: (i: TeamInvitation) => <span className="font-medium">{i.email}</span> },
  { id: 'roleName', label: msg('Role'), cell: (i: TeamInvitation) => (i.roleName ? tr(i.roleName) : '—') },
  { id: 'status', label: msg('Status'), sortable: true, cell: (i: TeamInvitation) => <Standing status={i.status} /> },
  { id: 'invitedBy', label: msg('Invited by'), cell: (i: TeamInvitation) => i.invitedBy || '—' },
  {
    id: 'createdAt',
    label: msg('Sent'),
    sortable: true,
    cell: (i: TeamInvitation) => (i.sentCount > 1 ? `${when(i.lastSentAt)} (${count(i.sentCount, 'time')})` : when(i.lastSentAt)),
  },
  { id: 'expiresAt', label: msg('Answer by'), sortable: true, cell: (i: TeamInvitation) => onDay(i.expiresAt) },
]

const open = (i: TeamInvitation) => i.status === 'pending' || i.status === 'expired'

function Invitations({ team }: { team: TeamDetail }) {
  const changed = useTeamsChanged()
  const [inviting, setInviting] = useState(false)
  const mayInvite = team.permissions.includes(teamMay.invite)
  const then = (run: (i: TeamInvitation) => Promise<unknown>) => async ([i]: TeamInvitation[]) => {
    try {
      await run(i)
    } finally {
      await changed()
    }
  }
  const list = defineList<TeamInvitation>({
    key: invitationList(team.id),
    fetch: (params) => teamsApi.invitations(team.id, params),
    id: (i) => i.id,
    name: (i) => i.email,
    defaultSort: '-createdAt',
    search: tr('Search by email'),
    empty: tr('No invitations yet'),
    columns,
    filters: [{ name: 'status', label: tr('Status'), options: invitationStatusOptions }],
    actions: mayInvite
      ? [
          {
            id: 'resend',
            label: tr('Send again'),
            icon: MailIcon,
            available: open,
            run: then((i) => teamsApi.resend(team.id, i.id)),
            done: ([i]) => tr('Invitation sent to {email}.', { email: i.email }),
          },
          {
            id: 'cancel',
            label: tr('Cancel invitation'),
            icon: XIcon,
            destructive: true,
            available: open,
            confirm: ([i]) => ({ title: tr('Cancel this invitation?'), description: tr('The link sent to {email} stops working.', { email: i.email }), action: tr('Cancel invitation') }),
            run: then((i) => teamsApi.cancel(team.id, i.id)),
            done: ([i]) => tr('Invitation to {email} cancelled.', { email: i.email }),
          },
        ]
      : undefined,
  })
  return (
    <ListPage
      above={<TeamNav team={team} current="invitations" />}
      title={tr('Invitations')}
      description={tr('Who has been asked to join {name}.', { name: team.name })}
      list={list}
      create={mayInvite ? { label: tr('Invite member'), onClick: () => setInviting(true) } : undefined}
    >
      <InviteDialog team={team} open={inviting} onOpenChange={setInviting} />
    </ListPage>
  )
}

export default function InvitationsPage() {
  return <WithTeam needs={teamMay.viewMembers}>{(team) => <Invitations team={team} />}</WithTeam>
}
