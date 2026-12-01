import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'

import { rolesApi } from '@/api'
import { FormPage } from '@/components/app/form'
import { RoleFields, roleKey, roleRules } from '@/features/roles/model'
import { toast } from '@/lib/toast'

export default function NewRolePage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  return (
    <FormPage
      title="Add role"
      description="It starts with no permissions."
      back={{ to: '/roles', label: 'Roles' }}
      submitLabel="Add role"
      schema={roleRules}
      defaultValues={{ name: '', description: '' }}
      onSubmit={async (input) => {
        const added = await rolesApi.create(input)
        toast.success(`Added the role ${added.name}.`)
        await client.invalidateQueries({ queryKey: [roleKey] })
        navigate(`/roles/${added.id}`)
      }}
    >
      <RoleFields />
    </FormPage>
  )
}
