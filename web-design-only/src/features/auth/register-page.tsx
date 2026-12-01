import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation } from 'react-router-dom'
import { z } from '@/lib/zod'

import { authApi } from '@/api'
import { Form, PasswordField, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { Loading } from '@/auth/guards'
import { sessionKey } from '@/auth/session'
import { AuthLayout } from '@/features/auth/auth-layout'
import { twice } from '@/features/auth/rules'
import { messageOf } from '@/lib/format'

const rules = twice.safeExtend({
  name: z.string().trim().min(1, 'Enter your name.').max(80, 'Use at most 80 characters.'),
  email: z.email('Enter a valid email address.'),
})

export default function RegisterPage() {
  const client = useQueryClient()
  const { search } = useLocation()
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  return (
    <AuthLayout
      title="Create an account"
      description="It takes a minute."
      footer={<>Already have one? <Link to={`/sign-in${search}`} className="font-medium text-primary-strong hover:underline">Sign in</Link></>}
    >
      {config.error ? (
        <Problem retry={() => void config.refetch()}>{messageOf(config.error)}</Problem>
      ) : !config.data ? (
        <Loading />
      ) : !config.data.allowRegistration ? (
        <p className="text-center">Registration is closed. Ask an administrator for an account.</p>
      ) : (
        <Form
          schema={rules}
          defaultValues={{ name: '', email: '', password: '', again: '' }}
          submitLabel="Create account"
          onSubmit={async ({ name, email, password }) => {
            const { user, permissions } = await authApi.register({ name, email, password })
            client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' })
            client.setQueryData(sessionKey, { user, permissions })
          }}
        >
          <TextField name="name" label="Name" autoComplete="name" autoFocus />
          <TextField name="email" label="Email" type="email" autoComplete="username" />
          <PasswordField name="password" label="Password" autoComplete="new-password" description="At least 8 characters." />
          <PasswordField name="again" label="Password again" autoComplete="new-password" />
        </Form>
      )}
    </AuthLayout>
  )
}
