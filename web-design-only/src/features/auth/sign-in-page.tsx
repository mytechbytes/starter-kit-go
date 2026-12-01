import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation } from 'react-router-dom'
import { z } from '@/lib/zod'

import { authApi } from '@/api'
import { isDemo } from '@/api/config'
import { Form, PasswordField, TextField } from '@/components/app/form'
import { farewellKey, sessionKey } from '@/auth/session'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'

const rules = z.object({
  email: z.email('Enter a valid email address.'),
  password: z.string().min(1, 'Enter your password.'),
})

export default function SignInPage() {
  const client = useQueryClient()
  const { search, state } = useLocation()
  // Said by the page that sent the person here, such as after a new password.
  const notice = (state as { notice?: string } | null)?.notice ?? client.getQueryData<string>(farewellKey)
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  return (
    <AuthLayout
      title="Sign in"
      description="Welcome back."
      footer={config.data?.allowRegistration && <>New here? <Link to={`/register${search}`} className="font-medium text-primary-strong hover:underline">Create an account</Link></>}
    >
      {notice && <Notice>{notice}</Notice>}
      <Form
        schema={rules}
        defaultValues={{ email: '', password: '' }}
        submitLabel="Sign in"
        onSubmit={async (input) => {
          const { user, permissions } = await authApi.signIn(input)
          client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' }) // nothing of the last person
          client.setQueryData(sessionKey, { user, permissions }) // the guard moves on from here
        }}
      >
        <TextField name="email" label="Email" type="email" autoComplete="username" autoFocus />
        <PasswordField name="password" label="Password" autoComplete="current-password" />
        <Link to="/forgot-password" className="-mt-2 justify-self-end text-sm font-medium text-primary-strong hover:underline">
          Forgot password?
        </Link>
      </Form>
      {isDemo && (
        <p className="rounded-lg bg-muted p-3 text-center text-xs text-secondary-foreground">
          Demo accounts: admin@, manager@ or viewer@example.com, with the password in <code>data.json</code>.
        </p>
      )}
    </AuthLayout>
  )
}
