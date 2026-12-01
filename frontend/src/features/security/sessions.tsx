// Where the account is signed in, with a way to sign each place out.
import { useQuery, useQueryClient } from '@tanstack/react-query'

import { type SessionInfo, authApi, securityApi } from '@/api'
import { confirm } from '@/components/app/confirm'
import { Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { RowButton } from '@/features/settings/edit-value'
import { useLeave } from '@/features/security/leave'
import { securityKey } from '@/features/security/overview'
import { ago, messageOf, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

/** "Chrome on macOS", as far as the browser said. */
export const deviceName = (s: { browser: string; os: string }) =>
  s.browser && s.os ? tr('{browser} on {os}', { browser: s.browser, os: s.os }) : s.browser || s.os || tr('Unknown device')

const methods: Record<string, string> = { password: msg('password'), otp: msg('mobile code'), passkey: msg('passkey'), google: 'Google', microsoft: 'Microsoft', apple: 'Apple' }
export const methodName = (method: string) => tr(methods[method] ?? method)

export function Sessions() {
  const client = useQueryClient()
  const leave = useLeave()
  const key = [...securityKey, 'sessions']
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: securityApi.sessions })

  const end = async (session: SessionInfo) => {
    const name = deviceName(session)
    if (!(await confirm({ title: tr('Sign out {name}?', { name }), description: tr('It has to sign in again.'), action: tr('Sign out') }))) return
    try {
      await securityApi.revokeSession(session.id)
      toast.success(tr('Signed out {name}.', { name }))
    } catch (failure) {
      toast.error(messageOf(failure))
    }
    await client.invalidateQueries({ queryKey: securityKey })
  }

  return (
    <SettingsPanel title={tr('Where you are signed in')} note={tr('Sign out anything you do not recognise, then change your password.')}>
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="my-4 h-32" />
      ) : (
        data.map((session) => (
          <SettingRow
            key={session.id}
            title={deviceName(session)}
            description={tr('Signed in {when} with {value}{value2}. Last active {ago}.', { when: when(session.createdAt), value: methodName(session.method), value2: session.ip ? tr(' from {ip}', { ip: session.ip }) : '', ago: ago(session.lastActiveAt) })}
            tag={session.current ? <Status tone="good">{tr('This device')}</Status> : undefined}
          >
            {!session.current && (
              <Button variant="ghost" aria-label={tr('Sign out {value}', { value: deviceName(session) })} onClick={() => void end(session)}>{tr('Sign out')}</Button>
            )}
          </SettingRow>
        ))
      )}
      <SettingRow title={tr('Sign out everywhere')} description={tr('Ends your sign-in on every device, this one too.')}>
        <RowButton
          aria-label={tr('Sign out of every device')}
          onClick={async () => {
            if (!(await confirm({ title: tr('Sign out everywhere?'), description: tr('Every device, this one too, has to sign in again.'), action: tr('Sign out') }))) return
            try {
              await authApi.signOutEverywhere()
              leave(tr('You are signed out on every device.'))
            } catch (failure) {
              toast.error(messageOf(failure))
            }
          }}
        >{tr('Sign out')}</RowButton>
      </SettingRow>
    </SettingsPanel>
  )
}
