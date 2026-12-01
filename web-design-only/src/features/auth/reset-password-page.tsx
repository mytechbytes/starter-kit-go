import { useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from 'react-router-dom'

import { passwordApi } from '@/api'
import { token as signInToken } from '@/api/client'
import { Form, PasswordField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Loading } from '@/auth/guards'
import { sessionKey } from '@/auth/session'
import { AuthLayout } from '@/features/auth/auth-layout'
import { useCheckedLink, useLinkToken } from '@/features/auth/link'
import { twice } from '@/features/auth/rules'
import { messageOf } from '@/lib/format'

export default function ResetPasswordPage() {
  const navigate = useNavigate()
  const client = useQueryClient()
  const token = useLinkToken()
  const link = useCheckedLink('reset', token, passwordApi.check)

  return (
    <AuthLayout
      title="Choose a new password"
      description={link.data ? `For ${link.data.email}` : 'From the link in your email.'}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">Back to sign in</Link>}
    >
      {link.expired ? (
        <>
          <Problem>This link has expired or was already used.</Problem>
          <Link to="/forgot-password" className={buttonVariants()}>Send a new link</Link>
        </>
      ) : link.error ? (
        <Problem retry={() => void link.refetch()}>{messageOf(link.error)}</Problem>
      ) : !link.data ? (
        <Loading />
      ) : (
        <Form
          schema={twice}
          defaultValues={{ password: '', again: '' }}
          submitLabel="Change password"
          onSubmit={async ({ password }) => {
            await passwordApi.reset(token, password)
            // The old password's sign-ins are over, this browser's too.
            signInToken.set(undefined)
            client.setQueryData(sessionKey, null)
            navigate('/sign-in', { replace: true, state: { notice: 'Your password is changed. Sign in with the new one.' } })
          }}
        >
          <input type="email" autoComplete="username" value={link.data.email} readOnly hidden />
          <PasswordField name="password" label="New password" autoComplete="new-password" description="At least 8 characters." />
          <PasswordField name="again" label="New password again" autoComplete="new-password" />
        </Form>
      )}
    </AuthLayout>
  )
}
