// An account's passkeys: adding one with this browser, and removing them.
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'

import { type PasskeyList, type SecurityOverview, passkeysApi } from '@/api'
import { FormDialog, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import { SettingRow } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { securityKey, useSecurityChanged } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { RowButton } from '@/features/settings/edit-value'
import { messageOf, onDay, when } from '@/lib/format'
import { passkeys } from '@/lib/passkeys'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const name = z.string().trim().min(1, msg('Enter a name.')).max(60, msg('Use at most 60 characters.'))

export function PasskeyRows({ overview }: { overview: SecurityOverview }) {
  const changed = useSecurityChanged()
  const { data, error, refetch } = useQuery({ queryKey: [...securityKey, 'passkeys'], queryFn: passkeysApi.list })
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<PasskeyList['items'][number] | null>(null)
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data) return <Skeleton className="my-4 h-16" />
  // Nothing to show where passkeys cannot be used and none are kept.
  if (!data.available && data.items.length === 0) return null
  const mayAdd = data.available && passkeys.supported()
  return (
    <>
      <SettingRow
        title={tr('Passkeys')}
        description={
          !data.available
            ? tr('Passkeys cannot be used at the moment.')
            : passkeys.supported()
              ? tr('Sign in with your fingerprint, face or device PIN. No password to type, and no code besides.')
              : tr('This browser cannot make passkeys.')
        }
        tag={<Status tone={data.items.length ? 'good' : 'plain'}>{data.items.length ? tr('On') : tr('Off')}</Status>}
      >
        {mayAdd && <RowButton onClick={() => setAdding(true)}>{tr('Add a passkey')}</RowButton>}
      </SettingRow>
      {data.items.map((item) => (
        <SettingRow
          key={item.id}
          title={item.name}
          tag={item.synced ? <Status tone="info">{tr('Synced')}</Status> : undefined}
          description={`${tr('Added on {day}.', { day: onDay(item.createdAt) })} ${
            item.lastUsedAt ? tr('Last used {when}.', { when: when(item.lastUsedAt) }) : tr('Never used.')
          }`}
        >
          <Button variant="ghost" aria-label={tr('Remove {name}', { name: item.name })} onClick={() => setRemoving(item)}>{tr('Remove')}</Button>
        </SettingRow>
      ))}
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add a passkey')}
        description={tr('Name it after where it is kept, then follow your browser.')}
        submitLabel={tr('Continue')}
        schema={z.object({ name, currentPassword: proofRule(overview) })}
        defaultValues={{ name: '', currentPassword: '' }}
        onSubmit={async (input) => {
          const question = await passkeysApi.question({ currentPassword: input.currentPassword })
          const credential = await passkeys.create(question.options)
          await passkeysApi.add({ ceremony: question.ceremony, name: input.name, credential })
          toast.success(tr('The passkey is added.'))
          await changed()
        }}
      >
        <TextField name="name" label={tr('Name')} autoComplete="off" />
        <ProofField overview={overview} />
      </FormDialog>
      <FormDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={tr('Remove {name}?', { name: removing?.name ?? '' })}
        description={tr('It can no longer sign in to your account. Remove it from your device or password manager too.')}
        submitLabel={tr('Remove')}
        destructive
        schema={z.object({ currentPassword: proofRule(overview) })}
        defaultValues={{ currentPassword: '' }}
        onSubmit={async (input) => {
          await passkeysApi.remove(removing!.id, input)
          toast.success(tr('The passkey is removed.'))
          await changed()
        }}
      >
        <ProofField overview={overview} />
      </FormDialog>
    </>
  )
}
