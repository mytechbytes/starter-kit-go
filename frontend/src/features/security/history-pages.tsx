// What has happened: the attempts to sign in, and the changes to the account.
import { ArrowLeftIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import { type LoginAttempt, type SecurityEvent, securityApi } from '@/api'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { deviceName, methodName } from '@/features/security/sessions'
import { when } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

const reasons: Record<string, string> = {
  wrong_credentials: msg('Wrong email or password'),
  wrong_code: msg('Wrong mobile code'),
  wrong_second_step: msg('Wrong second step'),
  wrong_passkey: msg('Passkey not accepted'),
  email_unverified: msg('Email not confirmed'),
  account_disabled: msg('Account disabled'),
}

const logins = defineList<LoginAttempt>({
  key: 'logins',
  fetch: securityApi.logins,
  id: (a) => a.id,
  name: (a) => when(a.at),
  defaultSort: '-at',
  empty: msg('No sign-ins yet'),
  filters: [{ name: 'status', label: msg('Result'), options: [{ value: 'succeeded', label: msg('Signed in') }, { value: 'failed', label: msg('Failed') }] }],
  columns: [
    { id: 'at', label: msg('When'), sortable: true, always: true, cell: (a) => when(a.at) },
    {
      id: 'result',
      label: msg('Result'),
      cell: (a) => (a.success ? <Status tone="good">{tr('Signed in')}</Status> : <Status tone="bad">{reasons[a.reason] ?? msg('Failed')}</Status>),
    },
    { id: 'method', label: msg('With'), cell: (a) => methodName(a.method) },
    { id: 'device', label: msg('Device'), cell: deviceName },
    { id: 'ip', label: msg('Address'), cell: (a) => a.ip || '—' },
  ],
})

const events = defineList<SecurityEvent>({
  key: 'security-events',
  fetch: securityApi.activity,
  id: (e) => e.id,
  name: (e) => when(e.at),
  defaultSort: '-at',
  empty: msg('Nothing recorded yet'),
  columns: [
    { id: 'at', label: msg('When'), sortable: true, always: true, cell: (e) => when(e.at) },
    { id: 'action', label: msg('What'), cell: (e) => <span className="whitespace-normal first-letter:uppercase">{tr(e.action)}</span> },
    { id: 'device', label: msg('Device'), cell: deviceName },
    { id: 'ip', label: msg('Address'), cell: (e) => e.ip || '—' },
  ],
})

function Links({ other }: { other: { to: string; label: string } }) {
  return (
    <>
      <Link to="/settings/security" className={buttonVariants({ variant: 'ghost' })}>
        <ArrowLeftIcon />{tr('Security')}</Link>
      <Link to={other.to} className={buttonVariants({ variant: 'outline' })}>{tr(other.label)}</Link>
    </>
  )
}

export function LoginHistoryPage() {
  return (
    <ListPage
      title={tr('Sign-in history')}
      description={tr('Every attempt to sign in to your account, failed ones too.')}
      list={logins}
      actions={<Links other={{ to: '/settings/security/activity', label: tr('Account activity') }} />}
    />
  )
}

export function SecurityActivityPage() {
  return (
    <ListPage
      title={tr('Account activity')}
      description={tr('Changes to your account and how it is protected.')}
      list={events}
      actions={<Links other={{ to: '/settings/security/history', label: tr('Sign-in history') }} />}
    />
  )
}
