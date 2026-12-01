// Which role may do what: permissions down the side, roles across the top, ticks saved together.
import { Fragment, useEffect, useState } from 'react'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Spinner } from '@/components/ui/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { count } from '@/lib/format'
import { tr } from '@/lib/i18n'

export interface MatrixRole {
  id: string
  name: string
  /** A word under the name, such as that it is fixed. */
  note?: string
}

export interface MatrixPermission {
  key: string
  label: string
  group: string
}

const cell = (roleId: string, key: string) => `${roleId} ${key}`

/** The ticks changed and not yet saved. `granted` says what each role holds as saved. */
export function useTicks(granted: (roleId: string, key: string) => boolean) {
  // "roleId permission" → ticked.
  const [changes, setChanges] = useState<Record<string, boolean>>({})
  const pending = Object.keys(changes).length

  // Closing the tab would lose the ticks.
  useEffect(() => {
    if (!pending) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [pending])

  return {
    pending,
    has: (roleId: string, key: string) => changes[cell(roleId, key)] ?? granted(roleId, key),
    changed: (roleId: string, key: string) => cell(roleId, key) in changes,
    tick: (roleId: string, key: string, value: boolean) =>
      setChanges((before) => {
        const next = { ...before }
        if (value === granted(roleId, key)) delete next[cell(roleId, key)]
        else next[cell(roleId, key)] = value
        return next
      }),
    discard: () => setChanges({}),
    /** Forgets the ticks of roles that were saved; what could not be saved stays, to try again. */
    saved: (roleIds: string[]) =>
      setChanges((before) => Object.fromEntries(Object.entries(before).filter(([key]) => !roleIds.includes(key.split(' ')[0])))),
  }
}

export function PermissionMatrix({ roles, permissions, ticks, editable, saving }: {
  roles: MatrixRole[]
  permissions: MatrixPermission[]
  ticks: ReturnType<typeof useTicks>
  editable: (roleId: string, key: string) => boolean
  saving: boolean
}) {
  const groups = [...new Set(permissions.map((p) => p.group))]
  return (
    <div className="overflow-x-auto rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="sticky left-0 z-10 min-w-36 bg-card sm:min-w-56">{tr('Permission')}</TableHead>
            {roles.map((role) => (
              <TableHead key={role.id} className="min-w-24 text-center sm:min-w-32">
                {tr(role.name)}
                {role.note && <span className="block text-xs font-normal text-muted-foreground">{role.note}</span>}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {groups.map((group) => (
            <Fragment key={group}>
              <TableRow className="bg-muted/60 hover:bg-muted/60">
                <TableHead colSpan={roles.length + 1} scope="colgroup" className="h-8 text-xs tracking-wide uppercase">{tr(group)}</TableHead>
              </TableRow>
              {permissions.filter((p) => p.group === group).map((p) => (
                <TableRow key={p.key}>
                  <TableCell className="sticky left-0 z-10 max-w-40 bg-card whitespace-normal sm:max-w-none">
                    <span className="block">{tr(p.label)}</span>
                    <code className="hidden text-xs text-muted-foreground sm:inline">{p.key}</code>
                  </TableCell>
                  {roles.map((role) => (
                    <TableCell key={role.id} className={`[&:has([role=checkbox])]:pr-2 ${ticks.changed(role.id, p.key) ? 'bg-warning-soft' : ''}`}>
                      <Checkbox
                        className="mx-auto"
                        aria-label={`${tr(role.name)}: ${tr(p.label)}`}
                        checked={ticks.has(role.id, p.key)}
                        disabled={saving || !editable(role.id, p.key)}
                        onCheckedChange={(value) => ticks.tick(role.id, p.key, value)}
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
  )
}

export function UnsavedTicks({ ticks, saving, onSave }: { ticks: ReturnType<typeof useTicks>; saving: boolean; onSave: () => void }) {
  if (ticks.pending === 0) return null
  return (
    <div role="region" aria-label={tr('Unsaved changes')} className="sticky bottom-4 flex flex-wrap items-center gap-2 rounded-xl border bg-popover px-4 py-3 shadow-lg">
      <strong>{count(ticks.pending, 'unsaved change')}</strong>
      <span className="flex-1" />
      <Button variant="outline" disabled={saving} onClick={ticks.discard}>{tr('Discard')}</Button>
      <Button disabled={saving} onClick={onSave}>
        {saving && <Spinner />}
          {tr('Save changes')}
      </Button>
    </div>
  )
}
