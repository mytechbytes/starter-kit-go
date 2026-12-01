// The email address and mobile number an account is signed in to with.
import { PencilIcon } from 'lucide-react'
import { useState } from 'react'

import { type SecurityOverview, authApi, profileApi } from '@/api'
import { useQuery } from '@tanstack/react-query'
import { FormDialog, SelectField, TextField } from '@/components/app/form'
import { SettingRow } from '@/components/app/settings-layout'
import { Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { dialOptions } from '@/features/auth/countries'
import { RowButton } from '@/features/settings/edit-value'
import { useSecurityChanged } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr, trx } from '@/lib/i18n'

/** Runs a small action from a row, saying how it went. */
function useAct() {
  const changed = useSecurityChanged()
  const [busy, setBusy] = useState(false)
  const act = async (action: () => Promise<unknown>, done: string) => {
    setBusy(true)
    try {
      await action()
      toast.success(done)
    } catch (error) {
      toast.error(messageOf(error))
    }
    await changed()
    setBusy(false)
  }
  return { act, busy }
}

export function EmailRow({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const { act, busy } = useAct()
  const [editing, setEditing] = useState(false)
  const { email, pendingEmail, emailVerified } = overview
  return (
    <>
      <SettingRow
        title={tr('Email address')}
        description={tr('Where we write to you, and what you can sign in with.')}
        tag={email && !emailVerified ? <Status tone="warn">{tr('Not confirmed')}</Status> : undefined}
        value={email ?? tr('None')}
      >
        <RowButton aria-label={email ? tr('Change email address') : tr('Add email address')} onClick={() => setEditing(true)}>
          {email ? tr('Change') : tr('Add')}
          <PencilIcon />
        </RowButton>
      </SettingRow>
      {(pendingEmail || (email && !emailVerified)) && (
        <div role="group" aria-label={tr('Email waiting to be confirmed')} className="flex flex-wrap items-center justify-between gap-3 py-3">
          <p className="text-sm text-muted-foreground">
            {pendingEmail ? <>{trx('Waiting for you to open the link sent to {email}.', { email: <strong>{pendingEmail}</strong> })}</> : tr('Open the link we sent to confirm this address.')}
          </p>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" disabled={busy} onClick={() => void act(profileApi.resendEmailLink, tr('A new link is on its way.'))}>{tr('Send the link again')}</Button>
            {pendingEmail && (
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => void act(profileApi.cancelEmailChange, tr('The change is cancelled.'))}>{tr('Cancel change')}</Button>
            )}
          </div>
        </div>
      )}
      <FormDialog
        open={editing}
        onOpenChange={setEditing}
        title={email ? tr('Change your email') : tr('Add your email')}
        description={tr('We send a link to the new address. Nothing changes until you open it.')}
        submitLabel={tr('Send the link')}
        schema={z.object({ email: z.email(msg('Enter a valid email address.')), currentPassword: proofRule(overview) })}
        defaultValues={{ email: '', currentPassword: '' }}
        onSubmit={async (input) => {
          await profileApi.changeEmail(input)
          await changed()
          toast.success(tr('Check {email} for the link.', { email: input.email }))
        }}
      >
        <TextField name="email" label={tr('New email')} type="email" autoComplete="email" />
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}

export function PhoneRow({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const [step, setStep] = useState<'number' | 'code' | 'remove' | null>(null)
  const [sentTo, setSentTo] = useState('')
  const mobile = config.data?.mobile
  // Without text messages a number cannot be added; one that is there can still be removed.
  if (!mobile && !overview.phone) return null
  const dialog = (name: NonNullable<typeof step>) => ({ open: step === name, onOpenChange: (open: boolean) => setStep((now) => (open ? name : now === name ? null : now)) })
  return (
    <>
      <SettingRow title={tr('Mobile number')} description={tr('You can sign in with a code sent to it.')} value={overview.phone ?? tr('None')}>
        {mobile && (
          <RowButton aria-label={overview.phone ? tr('Change mobile number') : tr('Add mobile number')} onClick={() => setStep('number')}>
            {overview.phone ? tr('Change') : tr('Add')}
            <PencilIcon />
          </RowButton>
        )}
        {overview.phone && (
          <Button variant="ghost" aria-label={tr('Remove mobile number')} onClick={() => setStep('remove')}>{tr('Remove')}</Button>
        )}
      </SettingRow>
      {mobile && (
        <FormDialog
          {...dialog('number')}
          title={overview.phone ? tr('Change your mobile number') : tr('Add your mobile number')}
          description={tr('We send a code to it.')}
          submitLabel={tr('Send a code')}
          schema={z.object({ country: z.string(), phone: z.string().trim().min(1, msg('Enter your mobile number.')), currentPassword: proofRule(overview) })}
          defaultValues={{ country: mobile.defaultCountry, phone: '', currentPassword: '' }}
          onSubmit={async (input) => {
            const answer = await profileApi.requestPhoneCode(input)
            setSentTo(answer.phone)
            // After this dialog has closed itself.
            setTimeout(() => setStep('code'))
          }}
        >
          <SelectField name="country" label={tr('Country')} options={dialOptions(mobile.countries)} />
          <TextField name="phone" label={tr('Mobile number')} type="tel" autoComplete="tel-national" />
          <ProofField overview={overview} />
        </FormDialog>
      )}
      <FormDialog
        {...dialog('code')}
        title={tr('Enter the code')}
        description={tr('We sent a code to {sentTo}.', { sentTo })}
        submitLabel={tr('Confirm number')}
        schema={z.object({ code: z.string().trim().regex(/^\d{6}$/, msg('Enter the 6 digits.')) })}
        defaultValues={{ code: '' }}
        onSubmit={async ({ code }) => {
          await profileApi.confirmPhone({ phone: sentTo, code })
          await changed()
          toast.success(tr('Your mobile number is saved.'))
        }}
      >
        <TextField name="code" label={tr('Code')} inputMode="numeric" autoComplete="one-time-code" maxLength={6} />
      </FormDialog>
      <FormDialog
        {...dialog('remove')}
        title={tr('Remove your mobile number?')}
        description={tr('You will no longer be able to sign in with it.')}
        submitLabel={tr('Remove')}
        destructive
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          await profileApi.removePhone(input)
          await changed()
          toast.success(tr('Your mobile number is removed.'))
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}
