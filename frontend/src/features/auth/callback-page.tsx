// Where a visit to a provider ends when it led nowhere.
import { Link, useSearchParams } from 'react-router-dom'

import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { safeNext } from '@/auth/session'
import { AuthLayout } from '@/features/auth/auth-layout'
import { msg, tr } from '@/lib/i18n'

const reasons: Record<string, string> = {
  cancelled: msg('You did not finish signing in with the provider.'),
  expired: msg('That sign-in took too long or was already used. Please start again.'),
  failed: msg('We could not sign you in with the provider. Please try again.'),
  disabled: msg('This account is disabled. Ask an administrator.'),
  registration_closed: msg('Registration is closed. Ask an administrator for an account.'),
  identity_in_use: msg('That provider sign-in is connected to another account.'),
  provider_already_linked: msg('Your account already has a sign-in from this provider.'),
  switched_off: msg('Signing in this way is switched off.'),
}

export default function CallbackPage() {
  const [address] = useSearchParams()
  const next = safeNext(address.get('next'))
  return (
    <AuthLayout title={tr('Sign-in did not finish')} description={tr('Nothing was changed.')}>
      <Problem>{tr(reasons[address.get('error') ?? ''] ?? reasons.failed)}</Problem>
      {/* Someone signed in is sent straight on from the sign-in page, to where they were. */}
      <Link to={next === '/' ? '/sign-in' : `/sign-in?next=${encodeURIComponent(next)}`} className={buttonVariants()}>{tr('Continue')}</Link>
    </AuthLayout>
  )
}
