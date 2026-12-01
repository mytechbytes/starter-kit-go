import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'

import { rolesApi } from '@/api'
import { FormPage } from '@/components/app/form'
import { NewRoleFields, emptyRole, newRoleRules, roleKey } from '@/features/roles/model'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

export default function NewRolePage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  return (
    <FormPage
      title={tr('Add role')}
      description={tr('It starts with no permissions.')}
      back={{ to: '/roles', label: tr('Roles') }}
      submitLabel={tr('Add role')}
      schema={newRoleRules}
      defaultValues={emptyRole}
      onSubmit={async (input) => {
        const added = await rolesApi.create(input)
        toast.success(tr('Added the role {name}.', { name: added.name }))
        await client.invalidateQueries({ queryKey: [roleKey] })
        navigate(`/roles/${added.id}`)
      }}
    >
      <NewRoleFields />
    </FormPage>
  )
}
