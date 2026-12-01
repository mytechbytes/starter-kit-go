// Automatic payment: saving a card on the payment provider's page, so that plan invoices are charged to it.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

import { confirm } from '@/components/app/confirm'
import { FormDialog, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { leaving } from '@/features/security/connection-rows'
import { RowButton, rowButton } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { amountHint, amountOf, money } from '@/lib/money'
import { toast } from '@/lib/toast'
import { cn } from '@/lib/utils'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Autopay as State, billingApi } from './api'
import { billingKey } from './model'

const rules = z.object({
  contact: z.string().trim().refine((v) => /^\+?[0-9]{8,15}$/.test(v.replace(/[\s-]/g, '')), msg('Enter a mobile number of 8 to 15 digits.')),
  max: z.string().refine((v) => (amountOf(v, 'INR') ?? 0) >= 100, { error: () => amountHint('INR') }),
})

function SetUp({ teamId, open, onOpenChange }: { teamId: string; open: boolean; onOpenChange: (open: boolean) => void }) {
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={tr('Save a card')}
      description={tr('You enter the card on the payment provider’s page, which takes INR 1.00 to prove it and gives it back.')}
      submitLabel={tr('Continue')}
      schema={rules}
      defaultValues={{ contact: '', max: '15000.00' }}
      onSubmit={async (input) => {
        const { url } = await billingApi.startAutopay(teamId, { contact: input.contact, maxAmountMinor: amountOf(input.max, 'INR')! })
        leaving.to(url)
      }}
    >
      <TextField name="contact" label={tr('Mobile number')} type="tel" autoComplete="tel" description={tr('The payment provider needs one.')} />
      <TextField name="max" label={tr('Most charged at once (INR)')} inputMode="decimal" autoComplete="off" description={tr('Banks may ask you to approve charges above INR 15,000.')} />
    </FormDialog>
  )
}

export function Autopay({ teamId, mayChange }: { teamId: string; mayChange: boolean }) {
  const client = useQueryClient()
  const key = [billingKey, 'team', teamId, 'autopay']
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: () => billingApi.autopay(teamId) })
  const [open, setOpen] = useState(false)
  const waiting = data?.waiting
  const pending = waiting?.status === 'pending' || waiting?.status === 'creating'

  // Coming back from the provider's page, the provider is asked at once.
  useEffect(() => {
    if (pending && mayChange) void billingApi.checkAutopay(teamId).then((next) => client.setQueryData(key, next), () => undefined)
  }, [pending, mayChange, teamId]) // eslint-disable-line react-hooks/exhaustive-deps

  // Nothing to say where it cannot be set up and never was.
  if (data && !data.available && !data.active && !data.waiting) return null

  const check = async () => {
    try {
      const next: State = await billingApi.checkAutopay(teamId)
      client.setQueryData(key, next)
      if (next.waiting) toast.info(tr('The payment provider has not confirmed the card yet.'))
    } catch (failed) {
      toast.error(messageOf(failed))
    }
  }
  const remove = async () => {
    const sure = await confirm({
      title: tr('Stop automatic payment?'), description: tr('Invoices then wait to be paid. The saved card is forgotten.'),
      action: tr('Stop'), destructive: true,
    })
    if (!sure) return
    try {
      await billingApi.removeAutopay(teamId)
      toast.success(tr('Automatic payment is off.'))
    } catch (failed) {
      toast.error(messageOf(failed))
    }
    await client.invalidateQueries({ queryKey: key })
  }
  return (
    <Card>
      <CardContent>
        <SettingsPanel title={tr('Automatic payment')} note={tr('Plan invoices are charged to a saved card. It can take a day or two to go through.')}>
          {error && <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>}
          {data?.active && (
            <SettingRow
              title={data.active.label}
              description={tr('Up to {amount} at a time.', { amount: money(data.active.maxAmountMinor, data.active.currency) })}
              tag={<Status tone="good">{tr('On')}</Status>}
            >
              {mayChange && <RowButton onClick={() => void remove()}>{tr('Stop')}</RowButton>}
            </SettingRow>
          )}
          {pending && (
            <SettingRow title={tr('A card is waiting to be confirmed')} description={tr('Save it on the payment provider’s page, then check here.')}>
              {mayChange && (
                <span className="flex flex-wrap gap-2">
                  {waiting.url && <a href={waiting.url} rel="noreferrer" className={cn(buttonVariants({ variant: 'outline' }), rowButton)}>{tr('Open the page')}</a>}
                  <Button variant="outline" onClick={() => void check()}>{tr('Check')}</Button>
                </span>
              )}
            </SettingRow>
          )}
          {waiting?.status === 'failed' && (
            <SettingRow title={tr('The last card could not be used')} description={tr('Save another to pay automatically.')} tag={<Status tone="bad">{tr('Failed')}</Status>} />
          )}
          {data && !data.active && !pending && <SettingRow title={tr('Off')} description={tr('Invoices wait to be paid.')} />}
          {data?.available && mayChange && (
            <SettingRow title={data.active ? tr('Use another card') : tr('Pay automatically')} description={tr('Rupees only.')}>
              <RowButton onClick={() => setOpen(true)}>{tr('Save a card')}</RowButton>
            </SettingRow>
          )}
        </SettingsPanel>
        <SetUp teamId={teamId} open={open} onOpenChange={setOpen} />
      </CardContent>
    </Card>
  )
}
