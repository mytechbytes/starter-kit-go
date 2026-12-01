import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { type Role, permissionsApi, rolesApi } from '@/api'
import { Lines, Part } from '@/components/app/details'
import { FormPage } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useCan, useSession } from '@/auth/session'
import { RoleFields, roleKey, roleRules, scopeNames } from '@/features/roles/model'
import { reaches } from '@/features/users/model'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

const back = { to: '/roles', label: msg('Roles') }

/** The first who have the role; all of them are found under Users, or in their teams. */
function Holders({ role }: { role: Role }) {
  const can = useCan()
  const { data, error, refetch } = useQuery({
    queryKey: [roleKey, 'one', role.id, 'members'],
    queryFn: () => rolesApi.members(role.id, { page: 1, pageSize: 10, sort: 'name', search: '', filters: {} }),
  })
  return (
    <Card>
      <CardContent>
        <Part title={tr('Who has it')} viewAll={data && role.scope === 'platform' && data.total > data.items.length ? `/users?role=${role.id}` : undefined}>
          {error ? (
            <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
          ) : !data ? (
            <Skeleton className="h-24" />
          ) : (
            <>
              <Lines
                empty={tr('Nobody yet.')}
                items={data.items.map((h) => ({
                  id: `${h.userId} ${h.teamId ?? ''}`,
                  person: h.name,
                  main: can(may.viewUsers) ? <Link to={`/users/${h.userId}`} className="font-semibold hover:underline">{h.name}</Link> : h.name,
                  note: [h.email, h.teamName].filter(Boolean).join(' · '),
                }))}
              />
              {data.total > data.items.length && <p className="text-muted-foreground">{tr('The first {count} of {total}.', { count: data.items.length, total: data.total })}</p>}
            </>
          )}
        </Part>
      </CardContent>
    </Card>
  )
}

export default function RolePage() {
  const { id = '' } = useParams()
  const client = useQueryClient()
  const can = useCan()
  const { permissions: mine } = useSession()
  const { data: role, error, refetch } = useQuery({ queryKey: [roleKey, 'one', id], queryFn: () => rolesApi.get(id) })
  const permissions = useQuery({ queryKey: ['permissions'], queryFn: permissionsApi.all, enabled: can(may.viewPermissions) })

  if (!role) {
    return (
      <>
        <PageHeader title={tr('Role')} back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-64" />}
      </>
    )
  }
  const mayEdit = can(may.updateRoles) && (role.scope === 'team' || reaches(mine, role))
  const held = (permissions.data ?? []).filter((p) => role.permissions.includes(p.key))
  const holders = role.scope === 'platform' ? count(role.userCount, 'user') : count(role.userCount, 'member')
  return (
    <FormPage
      key={`${role.id}-${role.name}-${role.description}`}
      title={role.system ? tr(role.name) : role.name}
      description={tr('{value} role. {holders} {value2} it.', { value: scopeNames[role.scope], holders, value2: role.userCount === 1 ? 'has' : 'have' })}
      back={back}
      readOnly={!mayEdit}
      schema={roleRules}
      defaultValues={{ name: role.name, description: role.description }}
      onSubmit={async (input) => {
        await rolesApi.update(role.id, input)
        toast.success(tr('Saved the role {name}.', { name: input.name }))
        await client.invalidateQueries({ queryKey: [roleKey] })
      }}
      aside={
        <div className="grid gap-4">
          <Card>
            <CardHeader>
              <CardTitle>{count(role.permissions.length, 'permission')}</CardTitle>
            </CardHeader>
            <CardContent className="grid gap-3">
              {role.permissions.length === 0 ? (
                <p className="text-muted-foreground">{tr('None yet.')}</p>
              ) : (
                <ul className="grid gap-1">{held.map((p) => <li key={p.key}>{tr(p.label)}</li>)}</ul>
              )}
              {can(may.viewPermissions) && (
                <Link to={role.scope === 'team' ? '/roles/permissions?scope=team' : '/roles/permissions'} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
                  {mayEdit && !role.locked ? tr('Change in permission mapping') : tr('See permission mapping')}
                </Link>
              )}
            </CardContent>
          </Card>
          {can(may.viewUsers) && <Holders role={role} />}
        </div>
      }
    >
      <RoleFields system={role.system} />
    </FormPage>
  )
}
