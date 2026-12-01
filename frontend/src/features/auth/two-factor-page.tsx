// The second step of signing in: a code from the authenticator app, or a recovery code.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { secondStepApi } from '@/api'
import { Form, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Loading } from '@/auth/guards'
import { AuthLayout } from '@/features/auth/auth-layout'
import { PasskeyButton } from '@/features/auth/passkey-button'
import { useEnter } from '@/features/auth/use-enter'
import { DataError } from '@/data/source'
import { messageOf } from '@/lib/format'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({ code: z.string().trim().min(6, msg('Enter the code.')).max(20, msg('That is too long.')) })

export default function TwoFactorPage() {
  const enter = useEnter()
  const waiting = useQuery({
    queryKey: ['second-step'],
    queryFn: secondStepApi.pending,
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const expired = waiting.error instanceof DataError && waiting.error.status === 410
  return (
    <AuthLayout
      title={tr('Two-step verification')}
      description={tr('One more step to sign in.')}
      footer={<Link to="/sign-in" className="font-medium text-primary-strong hover:underline">{tr('Back to sign in')}</Link>}
    >
      {expired ? (
        <>
          <Problem>{messageOf(waiting.error)}</Problem>
          <Link to="/sign-in" className={buttonVariants()}>{tr('Start again')}</Link>
        </>
      ) : waiting.error ? (
        <Problem retry={() => void waiting.refetch()}>{messageOf(waiting.error)}</Problem>
      ) : !waiting.data ? (
        <Loading />
      ) : (
        <>
          <Form schema={rules} defaultValues={{ code: '' }} submitLabel={tr('Verify')} onSubmit={async ({ code }) => enter(await secondStepApi.verify(code))}>
            <TextField
              name="code"
              label={tr('Code')}
              autoComplete="one-time-code"
              autoFocus
              description={tr('The 6 digits from your authenticator app, or one of your recovery codes.')}
            />
          </Form>
          {waiting.data.passkey && <PasskeyButton label={tr('Use a passkey instead')} ask={secondStepApi.passkeyQuestion} send={secondStepApi.passkey} />}
        </>
      )}
    </AuthLayout>
  )
}
