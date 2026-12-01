import { z } from '@/lib/zod'

import type { Role } from '@/api'
import { SelectField, TextField } from '@/components/app/form'
import { msg, tr } from '@/lib/i18n'

export const roleKey = 'roles'

export const scopeNames: Record<Role['scope'], string> = { platform: msg('Platform'), team: msg('Team') }
export const scopeOptions = Object.entries(scopeNames).map(([value, label]) => ({ value, label }))

const words = {
  name: z.string().trim().min(1, msg('Enter a name.')).max(40, msg('Use at most 40 characters.')),
  description: z.string().trim().max(200, msg('Use at most 200 characters.')),
}
export const roleRules = z.object(words)
export const newRoleRules = z.object({ ...words, scope: z.enum(['platform', 'team']) })
export const emptyRole = { name: '', description: '', scope: 'platform' as const }

export function RoleFields({ system }: { system?: boolean }) {
  return (
    <>
      <TextField name="name" label={tr('Name')} autoComplete="off" disabled={system} description={system ? tr('A built-in role keeps its name.') : undefined} />
      <TextField name="description" label={tr('Description')} autoComplete="off" />
    </>
  )
}

/** The fields of a new role: what it is for, then its words. */
export function NewRoleFields() {
  return (
    <>
      <SelectField
        name="scope"
        label={tr('Kind')}
        options={[{ value: 'platform', label: tr('Platform: held by users') }, { value: 'team', label: tr('Team: offered to every team') }]}
        description={tr('A role keeps its kind.')}
      />
      <RoleFields />
    </>
  )
}
