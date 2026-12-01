// Which role may do what: permissions down the side, roles across the top.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Fragment, useEffect, useState } from 'react'

import { type Role, permissionsApi, rolesApi } from '@/api'
import { PageHeader, Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { sessionKey, useCan, useSession } from '@/auth/session'
import { roleKey } from '@/features/roles/model'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'

/** The ticks changed and not yet saved: "roleId permission" → ticked. */
type Changes = Record<string, boolean>

export default function PermissionsPage() {
  const client = useQueryClient()
  const can = useCan()
  const { permissions: mine } = useSession()
  const roles = useQuery({ queryKey: [roleKey, 'all'], queryFn: rolesApi.all })
  const permissions = useQuery({ queryKey: ['permissions'], queryFn: permissionsApi.all })
  const [changes, setChanges] = useState<Changes>({})
  const [saving, setSaving] = useState(false)
  const pending = Object.keys(changes).length

  // Closing the tab would lose the ticks.
  useEffect(() => {
    if (!pending) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [pending])

  const header = <PageHeader title="Permission mapping" description="Tick what each role may do, then save." back={{ to: '/roles', label: 'Roles' }} />
  const error = roles.error ?? permissions.error
  if (!roles.data || !permissions.data) {
    return (
      <>
        {header}
        {error ? <Problem retry={() => { void roles.refetch(); void permissions.refetch() }}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }

  const has = (role: Role, key: string) => changes[`${role.id} ${key}`] ?? role.permissions.includes(key)
  // A locked role never changes; and nobody gives or takes what they do not have themselves.
  const editable = (role: Role, key: string) => can('roles.update') && !role.locked && mine.includes(key)
  const tick = (role: Role, key: string, value: boolean) =>
    setChanges((before) => {
      const next = { ...before }
      if (value === role.permissions.includes(key)) delete next[`${role.id} ${key}`]
      else next[`${role.id} ${key}`] = value
      return next
    })

  const save = async () => {
    setSaving(true)
    const changed = roles.data.filter((role) => permissions.data.some((p) => `${role.id} ${p.key}` in changes))
    const saved: string[] = []
    try {
      for (const role of changed) {
        await rolesApi.setPermissions(role.id, permissions.data.filter((p) => has(role, p.key)).map((p) => p.key))
        saved.push(role.id)
      }
      toast.success(`Saved ${count(changed.length, 'role')}.`)
    } catch (failure) {
      toast.error(messageOf(failure))
    }
    await client.invalidateQueries({ queryKey: [roleKey] })
    // What could not be saved stays ticked, to try again.
    setChanges((before) => Object.fromEntries(Object.entries(before).filter(([key]) => !saved.includes(key.split(' ')[0]))))
    // One's own access may be among what changed.
    await client.invalidateQueries({ queryKey: sessionKey })
    setSaving(false)
  }

  const groups = [...new Set(permissions.data.map((p) => p.group))]
  return (
    <>
      {header}
      <div className="overflow-x-auto rounded-xl border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="sticky left-0 z-10 min-w-36 bg-card sm:min-w-56">Permission</TableHead>
              {roles.data.map((role) => (
                <TableHead key={role.id} className="min-w-24 text-center sm:min-w-32">
                  {role.name}
                  {role.locked && <span className="block text-xs font-normal text-muted-foreground">Fixed</span>}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {groups.map((group) => (
              <Fragment key={group}>
                <TableRow className="bg-muted/60 hover:bg-muted/60">
                  <TableHead colSpan={roles.data.length + 1} scope="colgroup" className="h-8 text-xs tracking-wide uppercase">{group}</TableHead>
                </TableRow>
                {permissions.data.filter((p) => p.group === group).map((p) => (
                  <TableRow key={p.key}>
                    <TableCell className="sticky left-0 z-10 max-w-40 bg-card whitespace-normal sm:max-w-none">
                      <span className="block">{p.label}</span>
                      <code className="hidden text-xs text-muted-foreground sm:inline">{p.key}</code>
                    </TableCell>
                    {roles.data.map((role) => (
                      <TableCell key={role.id} className={`[&:has([role=checkbox])]:pr-2 ${`${role.id} ${p.key}` in changes ? 'bg-warning-soft' : ''}`}>
                        <Checkbox
                          className="mx-auto"
                          aria-label={`${role.name}: ${p.label}`}
                          checked={has(role, p.key)}
                          disabled={saving || !editable(role, p.key)}
                          onCheckedChange={(value) => tick(role, p.key, value)}
                        />
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </Fragment>
            ))}
          </TableBody>
        </Table>
      </div>
      {!can('roles.update') && <p className="text-sm text-muted-foreground">You can look at the mapping, not change it.</p>}
      {pending > 0 && (
        <div role="region" aria-label="Unsaved changes" className="sticky bottom-4 flex flex-wrap items-center gap-2 rounded-xl border bg-popover px-4 py-3 shadow-lg">
          <strong>{count(pending, 'unsaved change')}</strong>
          <span className="flex-1" />
          <Button variant="outline" disabled={saving} onClick={() => setChanges({})}>Discard</Button>
          <Button disabled={saving} onClick={() => void save()}>
            {saving && <Spinner />}
            Save changes
          </Button>
        </div>
      )}
    </>
  )
}
