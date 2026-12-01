import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'

import { usersApi } from '@/api'
import { FormPage } from '@/components/app/form'
import { UserFields, userKey, userRules } from '@/features/users/model'
import { toast } from '@/lib/toast'

export default function NewUserPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  return (
    <FormPage
      title="Add user"
      description="They are sent an invitation."
      back={{ to: '/users', label: 'Users' }}
      submitLabel="Add user"
      schema={userRules}
      defaultValues={{ name: '', email: '', roleId: 'viewer' }}
      onSubmit={async (input) => {
        const added = await usersApi.create(input)
        toast.success(`Invited ${added.name}.`)
        await client.invalidateQueries({ queryKey: [userKey] })
        navigate(`/users/${added.id}`)
      }}
    >
      <UserFields />
    </FormPage>
  )
}
