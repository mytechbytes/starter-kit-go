// Signing in with an email address and password, with a way back for an address not yet confirmed.
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { authApi, emailApi } from '@/api'
import { useCaptcha } from '@/components/app/captcha'
import { CheckboxField, Form, PasswordField, TextField } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { Notice } from '@/features/auth/auth-layout'
import { useEnter } from '@/features/auth/use-enter'
import { DataError } from '@/data/source'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({
  email: z.email(msg('Enter a valid email address.')),
  password: z.string().min(1, msg('Enter your password.')),
  remember: z.boolean(),
})

/** `link` connects a waiting provider once signed in. */
export function EmailSignIn({ email = '', link }: { email?: string; link?: boolean }) {
  const enter = useEnter()
  const signing = useCaptcha('sign_in')
  const resending = useCaptcha('email')
  // The address waiting to be confirmed, and whether another message was asked for.
  const [unconfirmed, setUnconfirmed] = useState<{ email: string; resent: boolean } | null>(null)
  return (
    <div className="grid gap-3">
      <Form
        schema={rules}
        defaultValues={{ email, password: '', remember: false }}
        submitLabel={tr('Sign in')}
        onSubmit={async (input) => {
          setUnconfirmed(null)
          try {
            enter(await signing.check((captchaToken) => authApi.signIn({ ...input, link, captchaToken })))
          } catch (error) {
            if (error instanceof DataError && error.code === 'email_unverified') setUnconfirmed({ email: input.email, resent: false })
            throw error
          }
        }}
      >
        <TextField name="email" label={tr('Email')} type="email" autoComplete="username" autoFocus={!email} />
        <PasswordField name="password" label={tr('Password')} autoComplete="current-password" />
        <Link to="/forgot-password" className="-mt-2 justify-self-end text-sm font-medium text-primary-strong hover:underline">{tr('Forgot password?')}</Link>
        <CheckboxField name="remember" label={tr('Remember me on this device')} />
        {signing.widget}
      </Form>
      {unconfirmed &&
        (unconfirmed.resent ? (
          <Notice>{tr('If that account is waiting, a new link is on its way.')}</Notice>
        ) : (
          <>
            {resending.widget}
            <Button
              variant="outline"
              onClick={async () => {
                try {
                  await resending.check((captchaToken) => emailApi.resend(unconfirmed.email, captchaToken))
                  setUnconfirmed({ ...unconfirmed, resent: true })
                } catch (error) {
                  toast.error(messageOf(error))
                }
              }}
            >{tr('Send the link again')}</Button>
          </>
        ))}
    </div>
  )
}
