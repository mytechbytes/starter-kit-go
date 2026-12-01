// A provider reported an address that already has an account. It is connected only once the person signs in to that
// account here, which shows it is theirs.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { authApi, linkApi } from '@/api'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Loading } from '@/auth/guards'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { EmailSignIn } from '@/features/auth/email-sign-in'
import { MethodTabs, useMethod } from '@/features/auth/method-tabs'
import { PhoneForm } from '@/features/auth/phone-form'
import { ProviderButtons, providerLabels } from '@/features/auth/provider-buttons'
import { messageOf } from '@/lib/format'
import { tr, trx } from '@/lib/i18n'

export default function LinkAccountPage() {
  const waiting = useQuery({ queryKey: ['waiting-link'], queryFn: linkApi.get, staleTime: Infinity, gcTime: 0, refetchOnWindowFocus: false, refetchOnReconnect: false })
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const method = useMethod(Boolean(config.data?.mobile))
  const failed = waiting.error ?? config.error
  return (
    <AuthLayout
      title={tr('Connect your account')}
      description={tr('Sign in to show the account is yours.')}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Back to sign in')}</Link>}
    >
      {failed ? (
        <>
          <Problem>{messageOf(failed)}</Problem>
          <Link to="/sign-in" className={buttonVariants()}>{tr('Start again')}</Link>
        </>
      ) : !waiting.data || !config.data ? (
        <Loading />
      ) : (
        <>
          <Notice>
            {trx('An account already uses {email}. Sign in to it to connect {provider}.', {
          email: <strong>{waiting.data.email}</strong>,
          provider: providerLabels[waiting.data.provider],
        })}
          </Notice>
          {config.data.mobile && <MethodTabs current={method} />}
          {method === 'mobile' && config.data.mobile ? (
            <PhoneForm mobile={config.data.mobile} link />
          ) : (
            <EmailSignIn email={waiting.data.email} link />
          )}
          <ProviderButtons providers={config.data.providers.filter((p) => p !== waiting.data.provider)} link />
        </>
      )}
    </AuthLayout>
  )
}
