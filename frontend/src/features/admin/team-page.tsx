// One team as an administrator sees it: who is in it, and what can be done about it.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeftIcon, CrownIcon, UserMinusIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'

import { type AdminTeam, type RoleHolder, allTeamsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan, useSession } from '@/auth/session'
import { rowsFor, useRunAction } from '@/components/app/actions'
import { FormDialog, SelectField, TextField } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { PageHeader, Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { TeamStanding, allTeamsKey, useTeamAdminActions } from '@/features/admin/team-actions'
import { Standing } from '@/features/teams/model'
import { count, messageOf, onDay } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'
import { added } from '@/core/modules'

const back = { to: '/admin/teams', label: msg('Teams') }

function Team({ team }: { team: AdminTeam }) {
  const can = useCan()
  const client = useQueryClient()
  const navigate = useNavigate()
  const actions = useTeamAdminActions()
  const { run, busy } = useRunAction(allTeamsKey)
  const mayChangeMembers = can(may.updateAllTeams) && !team.isPersonal
  const { user: me } = useSession()
  const [adding, setAdding] = useState(false)
  const roles = useQuery({ queryKey: [allTeamsKey, 'one', team.id, 'roles'], queryFn: () => allTeamsApi.roles(team.id), enabled: mayChangeMembers })
  const changed = () =>
    Promise.all([client.invalidateQueries({ queryKey: [allTeamsKey] }), client.invalidateQueries({ queryKey: [`all-team-members:${team.id}`] })])
  const list = defineList<RoleHolder>({
    key: `all-team-members:${team.id}`,
    fetch: (params) => allTeamsApi.members(team.id, params),
    id: (m) => m.memberId ?? m.userId,
    name: (m) => m.name,
    defaultSort: 'name',
    search: tr('Search by name or email'),
    empty: tr('Nobody is in this team'),
    columns: [
      {
        id: 'name',
        label: tr('Member'),
        sortable: true,
        always: true,
        cell: (m) => (
          <span className="grid">
            {can(may.viewUsers) ? <Link to={`/users/${m.userId}`} className="font-medium hover:underline">{m.name}</Link> : <span className="font-medium">{m.name}</span>}
            <span className="font-normal text-muted-foreground">{m.email}</span>
          </span>
        ),
      },
      { id: 'owner', label: tr('Owner'), cell: (m) => (m.userId === team.ownerId ? tr('Owner') : '—') },
      { id: 'status', label: tr('Status'), cell: (m) => <Standing status={m.status === 'suspended' ? 'suspended' : 'active'} /> },
    ],
    actions: mayChangeMembers
      ? [
          {
            id: 'owner',
            label: tr('Make owner'),
            icon: CrownIcon,
            available: (m) => m.status === 'active' && m.userId !== team.ownerId,
            confirm: ([m]) => ({
              title: tr('Make {name} the owner?', { name: m.name }),
              description: tr('{ownerName} keeps the role the settings give a former owner. Both are told.', { ownerName: team.ownerName }),
              action: tr('Make owner'),
            }),
            run: async ([m]) => {
              await allTeamsApi.transfer(team.id, m.memberId!)
              await changed()
            },
            done: ([m]) => tr('{name} now owns {name2}.', { name: m.name, name2: team.name }),
          },
          {
            id: 'remove',
            label: tr('Remove'),
            icon: UserMinusIcon,
            destructive: true,
            available: (m) => m.userId !== team.ownerId && m.userId !== me.id,
            confirm: ([m]) => ({
              title: tr('Remove {value}?', { value: m.name }),
              description: tr('They leave {name}. Their account is not changed.', { name: team.name }),
              action: tr('Remove'),
            }),
            run: async ([m]) => {
              await allTeamsApi.removeMember(team.id, m.memberId!)
              await changed()
            },
            done: ([m]) => tr('Removed {value}.', { value: m.name }),
          },
        ]
      : undefined,
  })
  const offered = actions.filter((a) => rowsFor(a, [team]).length > 0)
  return (
    <ListPage
      above={
        <Link to={back.to} className="inline-flex items-center gap-1 justify-self-start text-sm text-muted-foreground hover:text-foreground">
          <ArrowLeftIcon className="size-3.5" aria-hidden />
          {tr(back.label)}
        </Link>
      }
      title={team.name}
      description={[
        tr('Owned by {name}', { name: team.ownerName }), count(team.memberCount, 'member'),
        ...facts.map((fact) => fact.summary(team)), tr('made {date}', { date: onDay(team.createdAt) }),
      ].join(' · ')}
      list={list}
      create={mayChangeMembers && !team.archivedAt ? { label: tr('Add member'), onClick: () => setAdding(true) } : undefined}
      actions={
        <>
          <TeamStanding team={team} />
          {offered.map((a) => (
            <Button
              key={a.id}
              variant={a.destructive ? 'destructive' : 'outline'}
              disabled={busy}
              onClick={async () => {
                if ((await run(a, [team])) && a.id === 'delete') navigate(back.to)
              }}
            >
              {a.icon && <a.icon />}
              {tr(a.label)}
            </Button>
          ))}
        </>
      }
    >
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add member')}
        description={tr('Someone with an account joins {name} at once. They and the owner are told.', { name: team.name })}
        submitLabel={tr('Add')}
        schema={z.object({ email: z.email(msg('Enter a valid email address.')), roleId: z.string().min(1, msg('Choose a role.')) })}
        defaultValues={{ email: '', roleId: '' }}
        onSubmit={async (input) => {
          await allTeamsApi.addMember(team.id, input)
          toast.success(tr('Added {name}.', { name: input.email }))
          await changed()
        }}
      >
        <TextField name="email" label={tr('Email')} type="email" autoComplete="off" />
        {/* A team's own roles keep the names it gave them. */}
        <SelectField name="roleId" label={tr('Role')} options={(roles.data ?? []).map((r) => ({ value: r.id, label: r.name }))} />
      </FormDialog>
    </ListPage>
  )
}

/** What modules add to what is said of a team. */
const facts = added('teamFacts')

export default function AdminTeamPage() {
  const { teamId = '' } = useParams()
  const { data, error, refetch } = useQuery({ queryKey: [allTeamsKey, 'one', teamId], queryFn: () => allTeamsApi.get(teamId) })
  if (!data) {
    return (
      <>
        <PageHeader title={tr('Team')} back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-64" />}
      </>
    )
  }
  return <Team key={data.id} team={data} />
}
