import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router-dom'

import { type AuthConfig, authApi } from '@/api'
import { useCaptcha } from '@/components/app/captcha'
import { Form, PasswordField, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { Loading } from '@/auth/guards'
import { safeNext } from '@/auth/session'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { ExtraFields, NameFields, TermsField, detailRules, emptyDetails } from '@/features/auth/details-fields'
import { MethodTabs, useMethod } from '@/features/auth/method-tabs'
import { PasswordStrength } from '@/features/auth/password-strength'
import { PhoneForm } from '@/features/auth/phone-form'
import { ProviderButtons } from '@/features/auth/provider-buttons'
import { newPassword } from '@/features/auth/rules'
import { useEnter } from '@/features/auth/use-enter'
import { messageOf } from '@/lib/format'
import { z } from '@/lib/zod'
import { tr, trx } from '@/lib/i18n'

function EmailRegistration({ config, onSent }: { config: AuthConfig; onSent: (email: string) => void }) {
  const enter = useEnter()
  const human = useCaptcha('register', true)
  const required = config.requiredFields
  const rules = detailRules(required, true)
    .safeExtend({ password: newPassword, again: z.string() })
    .refine((v) => v.password === v.again, { path: ['again'], message: tr('The two passwords are not the same.') })
  return (
    <Form
      schema={rules}
      defaultValues={{ ...emptyDetails, password: '', again: '' }}
      submitLabel={tr('Create account')}
      onSubmit={async ({ again: _, ...input }) => {
        const result = await human.check((captchaToken) => authApi.register({ ...input, captchaToken }))
        if (result.status === 'verification_required') onSent(input.email)
        else enter(result)
      }}
    >
      <NameFields />
      <TextField name="email" label={tr('Email')} type="email" autoComplete="username" />
      <PasswordField name="password" label={tr('Password')} autoComplete="new-password" description={tr('At least 8 characters.')} />
      <PasswordStrength />
      <PasswordField name="again" label={tr('Password again')} autoComplete="new-password" />
      <ExtraFields required={required} />
      <TermsField />
      {human.widget}
    </Form>
  )
}

export default function RegisterPage() {
  const { search } = useLocation()
  const [address] = useSearchParams()
  const [sentTo, setSentTo] = useState('')
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const method = useMethod(Boolean(config.data?.mobile))

  if (sentTo) {
    return (
      <AuthLayout
        title={tr('Check your email')}
        description={tr('The link works once, for 24 hours.')}
        footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Back to sign in')}</Link>}
      >
        {/* The same words whether or not the address already has an account. */}
        <Notice>
          {trx('We sent a message to {email}. Open its link to continue.', { email: <strong>{sentTo}</strong> })}
        </Notice>
      </AuthLayout>
    )
  }
  return (
    <AuthLayout
      title={tr('Create an account')}
      description={tr('It takes a minute.')}
      footer={<>{trx('Already have one? {link}', { link: <Link to={`/sign-in${search}`} className="font-medium text-primary-strong hover:underline">{tr('Sign in')}</Link> })}</>}
    >
      {config.error ? (
        <Problem retry={() => void config.refetch()}>{messageOf(config.error)}</Problem>
      ) : !config.data ? (
        <Loading />
      ) : !config.data.allowRegistration ? (
        <p className="text-center">{tr('Registration is closed. Ask an administrator for an account.')}</p>
      ) : (
        <>
          {config.data.mobile && <MethodTabs current={method} />}
          {method === 'mobile' && config.data.mobile ? (
            <PhoneForm mobile={config.data.mobile} />
          ) : (
            <EmailRegistration config={config.data} onSent={setSentTo} />
          )}
          <ProviderButtons providers={config.data.providers} next={safeNext(address.get('next'))} />
        </>
      )}
    </AuthLayout>
  )
}
