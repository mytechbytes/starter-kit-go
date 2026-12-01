import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'

import { usersApi } from '@/api'
import { FormPage } from '@/components/app/form'
import { NewUserFields, newUserRules, userKey } from '@/features/users/model'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

export default function NewUserPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  return (
    <FormPage
      title={tr('Add user')}
      description={tr('They are emailed an invitation to choose their password.')}
      back={{ to: '/users', label: tr('Users') }}
      submitLabel={tr('Add user')}
      schema={newUserRules}
      defaultValues={{ name: '', email: '', roleId: '' }}
      onSubmit={async (input) => {
        const added = await usersApi.create(input)
        toast.success(tr('Invited {name}.', { name: added.user.name }))
        await client.invalidateQueries({ queryKey: [userKey] })
        navigate(`/users/${added.user.id}`)
      }}
    >
      <NewUserFields />
    </FormPage>
  )
}
