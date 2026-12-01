import { useQuery } from '@tanstack/react-query'
import { z } from '@/lib/zod'

import { type UserStatus, rolesApi } from '@/api'
import { SelectField, TextField } from '@/components/app/form'
import { Status } from '@/components/app/page'
import type { Option } from '@/components/app/select-one'
import { useSession } from '@/auth/session'

export const userKey = 'users'

export const statusNames: Record<UserStatus, string> = { active: 'Active', invited: 'Invited', disabled: 'Disabled' }
export const statusOptions: Option[] = Object.entries(statusNames).map(([value, label]) => ({ value, label }))

export const userRules = z.object({
  name: z.string().trim().min(1, 'Enter a name.').max(80, 'Use at most 80 characters.'),
  email: z.email('Enter a valid email address.'),
  roleId: z.string().min(1, 'Choose a role.'),
})

/** Every role, and those the signed-in person may give: none with more access than their own. */
export function useRoles() {
  const { permissions } = useSession()
  const { data = [] } = useQuery({ queryKey: ['roles', 'all'], queryFn: rolesApi.all })
  const options = data.map((r) => ({ value: r.id, label: r.name }))
  const assignable = data.filter((r) => r.permissions.every((p) => permissions.includes(p))).map((r) => ({ value: r.id, label: r.name }))
  return { roles: data, options, assignable }
}

/** The same fields in the dialog and on the pages. `current` is shown even if it could not be chosen again. */
export function UserFields({ current, own }: { current?: { value: string; label: string }; own?: boolean }) {
  const { assignable } = useRoles()
  const options = current && !assignable.some((o) => o.value === current.value) ? [current, ...assignable] : assignable
  return (
    <>
      <TextField name="name" label="Name" autoComplete="off" />
      <TextField name="email" label="Email" type="email" autoComplete="off" />
      <SelectField name="roleId" label="Role" options={options} disabled={own} description={own ? 'You cannot change your own role.' : undefined} />
    </>
  )
}

export function UserBadge({ status }: { status: UserStatus }) {
  const tone = status === 'active' ? 'good' : status === 'invited' ? 'warn' : 'plain'
  return <Status tone={tone}>{statusNames[status]}</Status>
}
