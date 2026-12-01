import { Link } from 'react-router-dom'
import { useState } from 'react'

import { type SecurityOverview, profileApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ConnectionRows } from '@/features/security/connection-rows'
import { EmailRow, PhoneRow } from '@/features/security/contact-rows'
import { PasskeyRows } from '@/features/security/passkey-rows'
import { useLeave } from '@/features/security/leave'
import { useOverview } from '@/features/security/overview'
import { PasswordRow } from '@/features/security/password-row'
import { ProofField, proofRule } from '@/features/security/proof'
import { Sessions } from '@/features/security/sessions'
import { TwoStepRow } from '@/features/security/two-step-row'
import { rowButton } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { cn } from '@/lib/utils'
import { z } from '@/lib/zod'
import { tr } from '@/lib/i18n'

/** The settings as the server has them, or what stands in while they load. */
function WithOverview({ children }: { children: (overview: SecurityOverview) => React.ReactNode }) {
  const { data, error, refetch } = useOverview()
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  return data ? children(data) : <Skeleton className="my-4 h-72" />
}

function Deactivate({ overview }: { overview: SecurityOverview }) {
  const leave = useLeave()
  const [asking, setAsking] = useState(false)
  return (
    <>
      <SettingRow title={tr('Deactivate my account')} description={tr('You cannot sign in until an administrator enables the account again. Nothing is deleted.')}>
        <Button variant="ghost" onClick={() => setAsking(true)}>{tr('Deactivate')}</Button>
      </SettingRow>
      <FormDialog
        open={asking}
        onOpenChange={setAsking}
        title={tr('Deactivate your account?')}
        description={tr('You are signed out. An administrator can enable the account again.')}
        submitLabel={tr('Deactivate')}
        destructive
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          await profileApi.deactivate(input)
          leave(tr('Your account is deactivated.'))
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}

export function SecuritySection() {
  return (
    <div className="grid gap-10">
      <SettingsPanel title={tr('Security')}>
        <WithOverview>
          {(overview) => (
            <>
              <EmailRow overview={overview} />
              <PhoneRow overview={overview} />
              <PasswordRow overview={overview} />
              <TwoStepRow overview={overview} />
              <PasskeyRows overview={overview} />
              <ConnectionRows overview={overview} />
              <SettingRow title={tr('History')} description={tr('Sign-in attempts, and changes to your account.')}>
                <Link to="/settings/security/history" className={cn(buttonVariants({ variant: 'outline' }), rowButton)}>{tr('View history')}</Link>
              </SettingRow>
              <Deactivate overview={overview} />
              <SettingRow title={tr('Delete account')} description={tr('Removes your account and what belongs to it, for good.')}>
                <Link to="/settings/delete" className="px-2.5 text-sm font-medium text-destructive hover:underline" aria-label={tr('Go to delete account')}>{tr('Delete')}</Link>
              </SettingRow>
            </>
          )}
        </WithOverview>
      </SettingsPanel>
      <Sessions />
    </div>
  )
}

function DeleteAccount({ overview }: { overview: SecurityOverview }) {
  const leave = useLeave()
  const [asking, setAsking] = useState(false)
  return (
    <>
      <SettingRow title={tr('Delete my account')} description={tr('Your account is removed for good. This cannot be undone. Export your data first if you want to keep it.')}>
        <Button variant="destructive" className="h-10 rounded-full px-5" onClick={() => setAsking(true)}>{tr('Delete my account')}</Button>
      </SettingRow>
      <FormDialog
        open={asking}
        onOpenChange={setAsking}
        title={tr('Delete your account for good?')}
        description={tr('Confirm it is you. This cannot be undone.')}
        submitLabel={tr('Delete account')}
        destructive
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          await profileApi.remove(input)
          leave(tr('Your account is deleted.'))
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}

export function DeleteSection() {
  return (
    <SettingsPanel title={tr('Delete account')}>
      <WithOverview>{(overview) => <DeleteAccount overview={overview} />}</WithOverview>
    </SettingsPanel>
  )
}
