// The last step of joining with a mobile number or a provider.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { type PendingRegistration, registrationApi } from '@/api'
import { Form, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Loading } from '@/auth/guards'
import { AuthLayout } from '@/features/auth/auth-layout'
import { ExtraFields, NameFields, TermsField, detailRules, emptyDetails } from '@/features/auth/details-fields'
import { providerLabels } from '@/features/auth/provider-buttons'
import { useEnter } from '@/features/auth/use-enter'
import { DataError } from '@/data/source'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'

function Finish({ pending }: { pending: PendingRegistration }) {
  const enter = useEnter()
  const required = pending.requiredFields
  return (
    <Form
      schema={detailRules(required, false)}
      defaultValues={{ ...emptyDetails, firstName: pending.firstName, lastName: pending.lastName, email: pending.email }}
      submitLabel={tr('Create account')}
      onSubmit={async (input) => enter(await registrationApi.complete(input))}
    >
      <NameFields />
      {pending.emailLocked ? (
        <Field>
          <FieldLabel htmlFor="proven-email">{tr('Email')}</FieldLabel>
          <Input id="proven-email" type="email" value={pending.email} readOnly className="bg-muted" />
        </Field>
      ) : (
        <div className="grid gap-1">
          <TextField name="email" label={required.includes('email') ? tr('Email') : tr('Email (optional)')} type="email" autoComplete="email" />
          <FieldDescription>{tr('We send a link to confirm it.')}</FieldDescription>
        </div>
      )}
      <ExtraFields required={required} />
      <TermsField />
    </Form>
  )
}

export default function CompleteProfilePage() {
  const pending = useQuery({ queryKey: ['registration'], queryFn: registrationApi.get, staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false })
  const how = !pending.data ? '' : pending.data.method === 'otp' ? tr('for {phone}', { phone: pending.data.phone }) : tr('with {value}', { value: providerLabels[pending.data.method] })
  const expired = pending.error instanceof DataError && pending.error.status === 410
  return (
    <AuthLayout
      title={tr('Almost done')}
      description={how ? tr('Create your account {how}.', { how }) : tr('Create your account.')}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Back to sign in')}</Link>}
    >
      {expired ? (
        <>
          <Problem>{messageOf(pending.error)}</Problem>
          <Link to="/sign-in" className={buttonVariants()}>{tr('Start again')}</Link>
        </>
      ) : pending.error ? (
        <Problem retry={() => void pending.refetch()}>{messageOf(pending.error)}</Problem>
      ) : !pending.data ? (
        <Loading />
      ) : (
        <Finish pending={pending.data} />
      )}
    </AuthLayout>
  )
}
