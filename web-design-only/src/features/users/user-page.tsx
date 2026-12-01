import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams } from 'react-router-dom'

import { usersApi } from '@/api'
import { isDemo } from '@/api/config'
import { DemoMail } from '@/components/app/demo-mail'
import { rowsFor, useRunAction } from '@/components/app/actions'
import { FormPage } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { sessionKey, useCan, useSession } from '@/auth/session'
import { useUserActions } from '@/features/users/actions'
import { UserBadge, UserFields, userKey, userRules } from '@/features/users/model'
import { messageOf, when } from '@/lib/format'
import { toast } from '@/lib/toast'

const back = { to: '/users', label: 'Users' }

export default function UserPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const client = useQueryClient()
  const can = useCan()
  const { user: me } = useSession()
  const { data: user, error, refetch } = useQuery({ queryKey: [userKey, 'one', id], queryFn: () => usersApi.get(id) })
  const actions = useUserActions()
  const { run, busy } = useRunAction(userKey)

  if (!user) {
    return (
      <>
        <PageHeader title="User" back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-64" />}
      </>
    )
  }
  const offered = actions.filter((a) => rowsFor(a, [user]).length > 0)
  const mayEdit = can('users.update')
  return (
    <FormPage
      key={`${user.id}-${user.name}-${user.email}-${user.roleId}`}
      title={user.name}
      description={mayEdit ? 'Edit this user.' : 'You can look at this user, not change them.'}
      back={back}
      readOnly={!mayEdit}
      schema={userRules}
      defaultValues={{ name: user.name, email: user.email, roleId: user.roleId }}
      onSubmit={async (input) => {
        await usersApi.update(user.id, input)
        toast.success(`Saved ${input.name}.`)
        await client.invalidateQueries({ queryKey: [userKey] })
        if (user.id === me.id) await client.invalidateQueries({ queryKey: sessionKey })
      }}
      aside={
        <div className="grid gap-4">
        {isDemo && user.status === 'invited' && mayEdit && (
          <DemoMail email={user.email} kind="invite" queryKey={userKey} none="No invitation is waiting. Resend it to get a new link." />
        )}
        <Card>
          <CardHeader>
            <CardTitle>Account</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-4">
            <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5">
              <dt className="text-muted-foreground">Status</dt><dd><UserBadge status={user.status} /></dd>
              <dt className="text-muted-foreground">Job title</dt><dd>{user.jobTitle ?? '—'}</dd>
              <dt className="text-muted-foreground">Phone</dt><dd>{user.phone ?? '—'}</dd>
              <dt className="text-muted-foreground">Last active</dt><dd>{when(user.lastActiveAt)}</dd>
              <dt className="text-muted-foreground">Joined</dt><dd>{when(user.createdAt)}</dd>
            </dl>
            {offered.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {offered.map((a) => (
                  <Button
                    key={a.id}
                    variant={a.destructive ? 'destructive' : 'outline'}
                    size="sm"
                    disabled={busy}
                    onClick={async () => {
                      // A deleted user has no page to stay on.
                      if ((await run(a, [user])) && a.id === 'delete') navigate('/users')
                    }}
                  >
                    {a.icon && <a.icon />}
                    {a.label}
                  </Button>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
        </div>
      }
    >
      <UserFields current={{ value: user.roleId, label: user.roleName }} own={user.id === me.id} />
    </FormPage>
  )
}
