import { useQuery } from '@tanstack/react-query'
import { z } from '@/lib/zod'

import { type Role, type UserStatus, rolesApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan, useSession } from '@/auth/session'
import { SelectField, TextField } from '@/components/app/form'
import { Status } from '@/components/app/page'
import type { Option } from '@/components/app/select-one'
import { msg, tr } from '@/lib/i18n'

export const userKey = 'users'

export const statusNames: Record<UserStatus, string> = {
  active: msg('Active'),
  invited: msg('Invited'),
  pending: msg('Pending'),
  suspended: msg('Suspended'),
  deactivated: msg('Deactivated'),
}
export const statusOptions: Option[] = Object.entries(statusNames).map(([value, label]) => ({ value, label }))

const name = z.string().trim().min(1, msg('Enter a name.')).max(80, msg('Use at most 80 characters.'))
const short = z.string().trim().max(80, msg('Use at most 80 characters.'))

/** Adding someone. The role may be left to the settings. */
export const newUserRules = z.object({ name, email: z.email(msg('Enter a valid email address.')), roleId: z.string() })

/** Changing an account. An address is left empty only by one that never had one. */
export const userRules = z.object({
  name,
  firstName: short,
  lastName: short,
  jobTitle: short,
  company: short,
  email: z.union([z.literal(''), z.email(msg('Enter a valid email address.'))]),
  roleId: z.string(),
})

/** Whether someone with these permissions may give a role: it can do nothing on the platform that they cannot. */
export const reaches = (permissions: string[], role: Role) =>
  role.permissions.filter((p) => p.startsWith('platform:')).every((p) => permissions.includes(p))

/** The platform roles, and those the signed-in person may give. Empty for someone who may not see roles. */
export function useRoles() {
  const { permissions } = useSession()
  const mayList = useCan()(may.viewRoles)
  const { data = [] } = useQuery({ queryKey: ['roles', 'platform'], queryFn: () => rolesApi.all('platform'), enabled: mayList })
  const options = data.map((r) => ({ value: r.id, label: r.name }))
  const assignable = data.filter((r) => reaches(permissions, r)).map((r) => ({ value: r.id, label: r.name }))
  return { roles: data, options, assignable }
}

/** The role of an account: those that may be given, with the one held shown even if it could not be chosen again. */
export function RoleField({ current, own, usual }: {
  current?: { value: string; label: string }
  own?: boolean
  /** Offers leaving the choice to the settings, for a new account. */
  usual?: boolean
}) {
  const { assignable } = useRoles()
  let options = current && !assignable.some((o) => o.value === current.value) ? [current, ...assignable] : assignable
  if (usual) options = [{ value: '', label: tr('The usual role for new accounts') }, ...options]
  return <SelectField name="roleId" label={tr('Role')} options={options} disabled={own} description={own ? tr('You cannot change your own role.') : undefined} />
}

/** The fields for adding someone, in the dialog and on the page. */
export function NewUserFields() {
  return (
    <>
      <TextField name="name" label={tr('Name')} autoComplete="off" />
      <TextField name="email" label={tr('Email')} type="email" autoComplete="off" />
      <RoleField usual />
    </>
  )
}

const statusTones = { active: 'good', invited: 'warn', pending: 'warn', suspended: 'bad', deactivated: 'plain' } as const

export function UserBadge({ status }: { status: UserStatus }) {
  return <Status tone={statusTones[status]}>{statusNames[status]}</Status>
}
