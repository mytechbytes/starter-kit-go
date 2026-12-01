import { z } from '@/lib/zod'

import { TextField } from '@/components/app/form'

export const roleKey = 'roles'

export const roleRules = z.object({
  name: z.string().trim().min(1, 'Enter a name.').max(40, 'Use at most 40 characters.'),
  description: z.string().trim().max(80, 'Use at most 80 characters.'),
})

export function RoleFields({ system }: { system?: boolean }) {
  return (
    <>
      <TextField name="name" label="Name" autoComplete="off" disabled={system} description={system ? 'A built-in role keeps its name.' : undefined} />
      <TextField name="description" label="Description" autoComplete="off" />
    </>
  )
}
