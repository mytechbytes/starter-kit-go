// Before a sensitive change the server asks that the person is still the account's: the password, or, for an account
// without one, a sign-in a few minutes old. These show whichever applies.
import { useState } from 'react'

import { type SecurityOverview, authApi } from '@/api'
import { PasswordField } from '@/components/app/form'
import { Button } from '@/components/ui/button'
import { useSignInAgain } from '@/features/security/leave'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

/** The rule for the input `ProofField` shows. */
export const proofRule = (overview: SecurityOverview) =>
  overview.hasPassword ? z.string().min(1, msg('Enter your current password.')) : z.string()

function SignInAgain() {
  const comeBack = useSignInAgain()
  const [busy, setBusy] = useState(false)
  return (
    <div role="note" className="grid gap-2 rounded-lg bg-warning-soft p-3 text-sm text-warning-strong">
      <p>{tr('To confirm it is you, sign in again, then come back here.')}</p>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="justify-self-start"
        disabled={busy}
        onClick={async () => {
          setBusy(true)
          try {
            await authApi.signOut()
          } catch (error) {
            toast.error(messageOf(error))
          }
          comeBack()
        }}
      >{tr('Sign in again')}</Button>
    </div>
  )
}

export function ProofField({ overview }: { overview: SecurityOverview }) {
  if (overview.hasPassword) return <PasswordField name="currentPassword" label={tr('Current password')} autoComplete="current-password" />
  return overview.recentSignIn ? null : <SignInAgain />
}
