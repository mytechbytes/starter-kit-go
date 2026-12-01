// Helping someone who cannot sign in. Both change how an account is signed in to, so the administrator shows again who
// they are; the server is what asks for it.
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'

import { type UserDetail, usersApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { FormDialog, TextField } from '@/components/app/form'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { userKey } from '@/features/users/model'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

export function SignInHelp({ account }: { account: UserDetail }) {
  const client = useQueryClient()
  const mayHelp = useCan()(may.recoverUsers) && account.manageable
  const overview = useOverview()
  const [asking, setAsking] = useState<'two-step' | 'address' | null>(null)
  const { user } = account
  const movable = user.status === 'active'
  if (!mayHelp || (!account.twoStep && !movable)) return null
  const close = (open: boolean) => !open && setAsking(null)
  return (
    <SettingsPanel title={tr('Help signing in')} note={tr('Be sure who you are talking to first: either of these can hand the account to someone else.')}>
      {account.twoStep && (
        <SettingRow title={tr('Turn off two-step verification')} description={tr('For someone who lost both their authenticator app and their recovery codes.')}>
          <Button variant="outline" onClick={() => setAsking('two-step')}>{tr('Turn off')}</Button>
        </SettingRow>
      )}
      {movable && (
        <SettingRow title={tr('Move to a new email address')} description={tr('For someone who can use neither their address nor another way of signing in.')}>
          <Button variant="outline" onClick={() => setAsking('address')}>{tr('Move account')}</Button>
        </SettingRow>
      )}
      {overview.data && (
        <>
          <FormDialog
            open={asking === 'two-step'}
            onOpenChange={close}
            title={tr('Turn off two-step verification for {name}?', { name: user.name })}
            description={tr('They are signed out everywhere and told. They should turn it on again.')}
            submitLabel={tr('Turn off')}
            destructive
            schema={z.object({ currentPassword: proofRule(overview.data) })}
            defaultValues={{ currentPassword: '' }}
            onSubmit={async (input) => {
              await usersApi.turnOffSecondStep(user.id, input)
              toast.success(tr('Two-step verification is off for {name}.', { name: user.name }))
              await client.invalidateQueries({ queryKey: [userKey] })
            }}
          >
            <ProofField overview={overview.data} />
          </FormDialog>
          <FormDialog
            open={asking === 'address'}
            onOpenChange={close}
            title={tr('Move the account of {name}', { name: user.name })}
            description={tr('A link goes to the new address. Following it sets the address and a new password, turns off two-step verification, disconnects providers and signs out every device. The old address is told, and signing in first cancels it.')}
            submitLabel={tr('Send the link')}
            destructive
            schema={z.object({ email: z.email(msg('Enter a valid email address.')), currentPassword: proofRule(overview.data) })}
            defaultValues={{ email: '', currentPassword: '' }}
            onSubmit={async (input) => {
              await usersApi.recover(user.id, input)
              toast.success(tr('A link was sent to {email}.', { email: input.email }))
              await client.invalidateQueries({ queryKey: [userKey] })
            }}
          >
            <TextField name="email" label={tr('New email address')} type="email" autoComplete="off" />
            <ProofField overview={overview.data} />
          </FormDialog>
        </>
      )}
    </SettingsPanel>
  )
}
