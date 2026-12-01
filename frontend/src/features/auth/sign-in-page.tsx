import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useLocation, useSearchParams } from 'react-router-dom'

import { authApi } from '@/api'
import { Problem } from '@/components/app/page'
import { Loading } from '@/auth/guards'
import { farewellKey, safeNext } from '@/auth/session'
import { AuthLayout, Notice } from '@/features/auth/auth-layout'
import { EmailSignIn } from '@/features/auth/email-sign-in'
import { MethodTabs, useMethod } from '@/features/auth/method-tabs'
import { PasskeyButton } from '@/features/auth/passkey-button'
import { PhoneForm } from '@/features/auth/phone-form'
import { ProviderButtons } from '@/features/auth/provider-buttons'
import { messageOf } from '@/lib/format'
import { tr, trx } from '@/lib/i18n'

export default function SignInPage() {
  const client = useQueryClient()
  const { search, state } = useLocation()
  const [address] = useSearchParams()
  // Said by the page that sent the person here, such as after a new password.
  const notice = (state as { notice?: string } | null)?.notice ?? client.getQueryData<string>(farewellKey)
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const method = useMethod(Boolean(config.data?.mobile))
  return (
    <AuthLayout
      title={tr('Sign in')}
      description={tr('Welcome back.')}
      footer={config.data?.allowRegistration && <>{trx('New here? {link}', { link: <Link to={`/register${search}`} className="font-medium text-primary-strong hover:underline">{tr('Create an account')}</Link> })}</>}
    >
      {notice && <Notice>{notice}</Notice>}
      {config.error ? (
        <Problem retry={() => void config.refetch()}>{messageOf(config.error)}</Problem>
      ) : !config.data ? (
        <Loading />
      ) : (
        <>
          {config.data.mobile && <MethodTabs current={method} />}
          {method === 'mobile' && config.data.mobile ? <PhoneForm mobile={config.data.mobile} /> : <EmailSignIn />}
          {config.data.passkeys && <PasskeyButton label={tr('Sign in with a passkey')} ask={authApi.passkeyQuestion} send={authApi.passkeySignIn} />}
          <ProviderButtons providers={config.data.providers} next={safeNext(address.get('next'))} />
        </>
      )}
    </AuthLayout>
  )
}
