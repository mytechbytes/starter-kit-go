import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'

import { permissionsApi, rolesApi } from '@/api'
import { FormPage } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useCan } from '@/auth/session'
import { RoleFields, roleKey, roleRules } from '@/features/roles/model'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'

const back = { to: '/roles', label: 'Roles' }

export default function RolePage() {
  const { id = '' } = useParams()
  const client = useQueryClient()
  const can = useCan()
  const { data: role, error, refetch } = useQuery({ queryKey: [roleKey, 'one', id], queryFn: () => rolesApi.get(id) })
  const permissions = useQuery({ queryKey: ['permissions'], queryFn: permissionsApi.all })

  if (!role) {
    return (
      <>
        <PageHeader title="Role" back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-64" />}
      </>
    )
  }
  const mayEdit = can('roles.update')
  const held = (permissions.data ?? []).filter((p) => role.permissions.includes(p.key))
  return (
    <FormPage
      key={`${role.id}-${role.name}-${role.description}`}
      title={role.name}
      description={`${count(role.userCount, 'user')} ${role.userCount === 1 ? 'has' : 'have'} this role.`}
      back={back}
      readOnly={!mayEdit}
      schema={roleRules}
      defaultValues={{ name: role.name, description: role.description }}
      onSubmit={async (input) => {
        await rolesApi.update(role.id, input)
        toast.success(`Saved the role ${input.name}.`)
        await client.invalidateQueries({ queryKey: [roleKey] })
      }}
      aside={
        <Card>
          <CardHeader>
            <CardTitle>{count(role.permissions.length, 'permission')}</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3">
            {held.length === 0 ? (
              <p className="text-muted-foreground">None yet.</p>
            ) : (
              <ul className="grid gap-1">{held.map((p) => <li key={p.key}>{p.label}</li>)}</ul>
            )}
            <Link to="/roles/permissions" className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              {mayEdit && !role.locked ? 'Change in permission mapping' : 'See permission mapping'}
            </Link>
          </CardContent>
        </Card>
      }
    >
      <RoleFields system={role.system} />
    </FormPage>
  )
}
