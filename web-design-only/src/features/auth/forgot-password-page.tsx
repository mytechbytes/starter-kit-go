import { useState } from 'react'
import { Link } from 'react-router-dom'

import { passwordApi } from '@/api'
import { isDemo } from '@/api/config'
import { DemoMail } from '@/components/app/demo-mail'
import { Form, TextField } from '@/components/app/form'
import { buttonVariants } from '@/components/ui/button'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { z } from '@/lib/zod'

const rules = z.object({ email: z.email('Enter a valid email address.') })

const back = <Link to="/sign-in" className="font-medium text-primary-strong hover:underline">Back to sign in</Link>

export default function ForgotPasswordPage() {
  const [sentTo, setSentTo] = useState('')

  if (sentTo) {
    return (
      <AuthLayout title="Check your email" description="The link works once, for an hour." footer={back}>
        {/* The same words whether or not there is such an account. */}
        <Notice>
          If <strong>{sentTo}</strong> has an account, a link to choose a new password is on its way.
        </Notice>
        {isDemo && <DemoMail email={sentTo} kind="reset" none="The demo sends nothing for an address without an active account." />}
        <button type="button" className={buttonVariants({ variant: 'outline' })} onClick={() => setSentTo('')}>
          Use a different address
        </button>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout title="Forgot password" description="We send a link to choose a new one." footer={back}>
      <Form
        schema={rules}
        defaultValues={{ email: '' }}
        submitLabel="Send the link"
        onSubmit={async ({ email }) => {
          await passwordApi.forgot(email)
          setSentTo(email)
        }}
      >
        <TextField name="email" label="Email" type="email" autoComplete="username" autoFocus />
      </Form>
    </AuthLayout>
  )
}
