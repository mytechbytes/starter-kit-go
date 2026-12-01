// Google, Microsoft and Apple: connecting them to this account and taking them off it.
import { useState } from 'react'
import { useEffect } from 'react'
import { useSearchParams } from 'react-router-dom'

import { type ProviderName, type SecurityOverview, securityApi } from '@/api'
import { FormDialog } from '@/components/app/form'
import { SettingRow } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { providerLabels } from '@/features/auth/provider-buttons'
import { RowButton } from '@/features/settings/edit-value'
import { useSecurityChanged } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { onDay } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { tr } from '@/lib/i18n'

/** Where the browser is sent to; replaced by tests, which cannot leave the page. */
export const leaving = { to: (url: string) => window.location.assign(url) }

export function ConnectionRows({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const [address, setAddress] = useSearchParams()
  const [asking, setAsking] = useState<{ provider: ProviderName; connect: boolean } | null>(null)
  // Providers that are set up, and any connected before one was switched off.
  const providers = [...new Set([...overview.providers, ...overview.connections.map((c) => c.provider)])]

  // Said once, on coming back from a provider.
  const linked = address.get('linked') as ProviderName | null
  useEffect(() => {
    if (!linked || !providerLabels[linked]) return
    toast.success(tr('{linked} is connected.', { linked: providerLabels[linked] }))
    setAddress({}, { replace: true })
  }, [linked, setAddress])

  if (providers.length === 0) return null
  const name = asking ? providerLabels[asking.provider] : ''
  return (
    <>
      {providers.map((provider) => {
        const connection = overview.connections.find((c) => c.provider === provider)
        const label = providerLabels[provider]
        return (
          <SettingRow
            key={provider}
            title={label}
            description={connection ? tr('Connected {day}. You can sign in with it.', { day: onDay(connection.connectedAt) }) : tr('Sign in with your {label} account.', { label })}
            value={connection ? (connection.email ?? 'Connected') : undefined}
          >
            {connection ? (
              <Button variant="ghost" aria-label={tr('Disconnect {label}', { label })} onClick={() => setAsking({ provider, connect: false })}>{tr('Disconnect')}</Button>
            ) : (
              <RowButton aria-label={tr('Connect {label}', { label })} onClick={() => setAsking({ provider, connect: true })}>{tr('Connect')}</RowButton>
            )}
          </SettingRow>
        )
      })}
      <FormDialog
        open={asking !== null}
        onOpenChange={(open) => !open && setAsking(null)}
        title={asking?.connect ? tr('Connect {name}', { name }) : tr('Disconnect {name}?', { name })}
        description={asking?.connect ? tr('You go to {name} and come back.', { name }) : tr('You will no longer be able to sign in with {name}.', { name })}
        submitLabel={asking?.connect ? tr('Continue') : tr('Disconnect')}
        destructive={asking ? !asking.connect : false}
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          if (!asking) return
          if (asking.connect) {
            leaving.to((await securityApi.connect(asking.provider, { ...input, next: '/settings/security' })).url)
          } else {
            await securityApi.disconnect(asking.provider, input)
            await changed()
            toast.success(tr('{value} is disconnected.', { value: providerLabels[asking.provider] }))
          }
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}
