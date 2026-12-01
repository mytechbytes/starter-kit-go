import { useState } from 'react'

import { type SecurityOverview, profileApi } from '@/api'
import { FormDialog, PasswordField } from '@/components/app/form'
import { SettingRow } from '@/components/app/settings-layout'
import { PasswordStrength } from '@/features/auth/password-strength'
import { newPassword } from '@/features/auth/rules'
import { RowButton } from '@/features/settings/edit-value'
import { useSecurityChanged } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { tr } from '@/lib/i18n'

export function PasswordRow({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const [open, setOpen] = useState(false)
  const has = overview.hasPassword
  // A password signs in together with an address known to be the person's.
  const possible = has || (overview.email !== null && overview.emailVerified)
  const action = has ? tr('Change password') : tr('Set a password')
  return (
    <>
      <SettingRow
        title={tr('Password')}
        description={possible ? tr('Set a unique password to protect your account.') : tr('Add and confirm an email address to sign in with a password.')}
        value={has ? undefined : tr('Not set')}
      >
        {possible && <RowButton onClick={() => setOpen(true)}>{action}</RowButton>}
      </SettingRow>
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title={action}
        description={tr('Your other devices are signed out.')}
        submitLabel={action}
        schema={z
          .object({ currentPassword: proofRule(overview), newPassword, again: z.string() })
          .refine((v) => v.newPassword === v.again, { path: ['again'], message: tr('The two passwords are not the same.') })}
        defaultValues={{ currentPassword: '', newPassword: '', again: '' }}
        onSubmit={async ({ currentPassword, newPassword }) => {
          await profileApi.changePassword({ currentPassword, newPassword })
          await changed()
          toast.success(has ? tr('Your password is changed.') : tr('Your password is set.'))
        }}
      >
        {/* Tells password managers which account this is. */}
        <input type="email" autoComplete="username" value={overview.email ?? ''} readOnly hidden />
        <ProofField overview={overview} />
        <PasswordField name="newPassword" label={tr('New password')} autoComplete="new-password" description={tr('At least 8 characters.')} />
        <PasswordStrength name="newPassword" />
        <PasswordField name="again" label={tr('New password again')} autoComplete="new-password" />
      </FormDialog>
    </>
  )
}
