// Following the link sent to an address. For a new account it also takes the password chosen, which shows that the
// person who made the account is the one who receives its mail.
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { emailApi } from '@/api'
import { CheckboxField, Form, PasswordField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { Button, buttonVariants } from '@/components/ui/button'
import { Loading } from '@/auth/guards'
import { sessionKey, useSessionQuery } from '@/auth/session'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { useCheckedLink, useLinkToken } from '@/features/auth/link'
import { PasswordStrength } from '@/features/auth/password-strength'
import { twice } from '@/features/auth/rules'
import { useEnter } from '@/features/auth/use-enter'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({ password: z.string().min(1, msg('Enter your password.')), remember: z.boolean() })

/** An address being added to an account, or replacing its own: only someone signed in to it may confirm. */
function Confirm({ token }: { token: string }) {
  const client = useQueryClient()
  const session = useSessionQuery()
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')

  if (done) {
    return (
      <>
        <Notice>{tr('Your email address is confirmed.')}</Notice>
        <Link to="/" className={buttonVariants()}>{tr('Continue')}</Link>
      </>
    )
  }
  if (session.data === undefined) return <Loading />
  if (!session.data) {
    return (
      <>
        <p className="text-center">{tr('Sign in to your account first, then open the link from your email again.')}</p>
        <Link to="/sign-in" className={buttonVariants()}>{tr('Sign in')}</Link>
      </>
    )
  }
  return (
    <>
      {problem && <Problem>{problem}</Problem>}
      <Button
        disabled={busy}
        onClick={async () => {
          setBusy(true)
          setProblem('')
          try {
            await emailApi.verify({ token })
            setDone(true)
            await client.invalidateQueries({ queryKey: sessionKey })
          } catch (error) {
            setProblem(messageOf(error))
          }
          setBusy(false)
        }}
      >{tr('Confirm this address')}</Button>
    </>
  )
}

/** For someone an administrator is helping back into their account: the address becomes theirs, with a new password. */
function Recover({ token, email }: { token: string; email: string }) {
  const navigate = useNavigate()
  const enter = useEnter()
  return (
    <Form
      schema={twice.and(z.object({ remember: z.boolean() }))}
      defaultValues={{ password: '', again: '', remember: false }}
      submitLabel={tr('Choose password and sign in')}
      onSubmit={async ({ password, remember }) => {
        const result = await emailApi.verify({ token, password, remember })
        enter(result)
        navigate('/', { replace: true })
        toast.success(tr('You are back in your account.'))
      }}
    >
      <input type="email" autoComplete="username" value={email} readOnly hidden />
      <PasswordField name="password" label={tr('New password')} autoComplete="new-password" description={tr('At least 8 characters.')} />
      <PasswordStrength />
      <PasswordField name="again" label={tr('New password again')} autoComplete="new-password" />
      <CheckboxField name="remember" label={tr('Remember me on this device')} />
    </Form>
  )
}

export default function VerifyEmailPage() {
  const navigate = useNavigate()
  const enter = useEnter()
  const token = useLinkToken()
  const link = useCheckedLink('email', token, emailApi.check)

  return (
    <AuthLayout
      title={link.data?.purpose === 'recover' ? tr('Get back into your account') : tr('Confirm your email')}
      description={link.data ? tr('For {email}', { email: link.data.email }) : tr('From the link in your email.')}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Go to sign in')}</Link>}
    >
      {link.expired ? (
        <Problem>{tr('This link has expired or was already used. Sign in to have a new one sent.')}</Problem>
      ) : link.error ? (
        <Problem retry={() => void link.refetch()}>{messageOf(link.error)}</Problem>
      ) : !link.data ? (
        <Loading />
      ) : link.data.purpose === 'recover' ? (
        <Recover token={token} email={link.data.email} />
      ) : link.data.purpose !== 'register' ? (
        <Confirm token={token} />
      ) : (
        <Form
          schema={rules}
          defaultValues={{ password: '', remember: false }}
          submitLabel={tr('Confirm and sign in')}
          onSubmit={async ({ password, remember }) => {
            const result = await emailApi.verify({ token, password, remember })
            enter(result)
            navigate('/', { replace: true })
            toast.success(tr('Your account is ready.'))
          }}
        >
          <input type="email" autoComplete="username" value={link.data.email} readOnly hidden />
          <PasswordField name="password" label={tr('Password')} autoComplete="current-password" description={tr('The one you chose when you created the account.')} />
          <CheckboxField name="remember" label={tr('Remember me on this device')} />
          <Link to="/forgot-password" className="-mt-2 justify-self-end text-sm font-medium text-primary-strong hover:underline">{tr('I did not choose this password')}</Link>
        </Form>
      )}
    </AuthLayout>
  )
}
