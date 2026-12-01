import { useState } from 'react'
import { Link } from 'react-router-dom'

import { passwordApi } from '@/api'
import { useCaptcha } from '@/components/app/captcha'
import { Form, TextField } from '@/components/app/form'
import { buttonVariants } from '@/components/ui/button'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

const rules = z.object({ email: z.email(msg('Enter a valid email address.')) })

const back = () => <Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Back to sign in')}</Link>

export default function ForgotPasswordPage() {
  const [sentTo, setSentTo] = useState('')
  const human = useCaptcha('email')

  if (sentTo) {
    return (
      <AuthLayout title={tr('Check your email')} description={tr('The link works once, for an hour.')} footer={back()}>
        {/* The same words whether or not there is such an account. */}
        <Notice>
          {trx('If {email} has an account, a link to choose a new password is on its way.', { email: <strong>{sentTo}</strong> })}
        </Notice>
        <button type="button" className={buttonVariants({ variant: 'outline' })} onClick={() => setSentTo('')}>{tr('Use a different address')}</button>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout title={tr('Forgot password')} description={tr('We send a link to choose a new one.')} footer={back()}>
      <Form
        schema={rules}
        defaultValues={{ email: '' }}
        submitLabel={tr('Send the link')}
        onSubmit={async ({ email }) => {
          await human.check((captchaToken) => passwordApi.forgot(email, captchaToken))
          setSentTo(email)
        }}
      >
        <TextField name="email" label={tr('Email')} type="email" autoComplete="username" autoFocus />
        {human.widget}
      </Form>
    </AuthLayout>
  )
}
