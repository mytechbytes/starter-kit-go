// Discounts an administrator gives when putting a team on a plan.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'

import { useCan } from '@/auth/session'
import { CheckboxField, FormDialog, SelectField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { RowButton } from '@/features/settings/edit-value'
import { count, messageOf } from '@/lib/format'
import { amountHint, amountOf, rateOf } from '@/lib/money'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Coupon, billingAdminApi } from './api'
import { billingKey, date, discountOf, useBillingChanged, useCurrencies } from './model'
import { billingMay } from './permissions'

/** An empty box, or a whole number from 1 up to a most. */
const upTo = (most: number, said: string) => z.string().trim().refine((v) => v === '' || (/^\d{1,6}$/.test(v) && Number(v) >= 1 && Number(v) <= most), said)

const kept = {
  description: z.string().trim().max(200, msg('Use at most 200 characters.')),
  maxUses: upTo(100_000, msg('Enter a number from 1 to 100,000, or leave it empty.')),
  validUntil: z.string(),
  active: z.boolean(),
}

const newRules = z
  .object({
    code: z.string().trim().regex(/^[A-Za-z0-9][A-Za-z0-9-]{1,29}$/, msg('Use 2 to 30 letters, numbers and dashes.')),
    kind: z.enum(['percent', 'amount']),
    value: z.string().trim(),
    currency: z.string(),
    periods: upTo(120, msg('Enter a number from 1 to 120, or leave it empty.')),
    ...kept,
  })
  .superRefine((c, ctx) => {
    if (c.kind === 'percent' && !(rateOf(c.value) ?? 0)) {
      ctx.addIssue({ code: 'custom', path: ['value'], message: msg('Enter a percentage above 0 and at most 100.') })
    }
    if (c.kind === 'amount' && !(amountOf(c.value, c.currency) ?? 0)) {
      ctx.addIssue({ code: 'custom', path: ['value'], message: amountHint(c.currency) })
    }
  })

const optional = (v: string) => (v === '' ? null : Number(v))

function NewCoupon({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const changed = useBillingChanged()
  const currencies = useCurrencies(open)
  return (
    <FormDialog
      open={open && currencies.data !== undefined}
      onOpenChange={onOpenChange}
      title={tr('Add coupon')}
      description={tr('What it takes off cannot be changed afterwards.')}
      submitLabel={tr('Add coupon')}
      schema={newRules}
      defaultValues={{ code: '', kind: 'percent' as const, value: '', currency: 'INR', periods: '', description: '', maxUses: '', validUntil: '', active: true }}
      onSubmit={async ({ kind, value, currency, periods, maxUses, ...input }) => {
        const saved = await billingAdminApi.createCoupon({
          ...input,
          percentBps: kind === 'percent' ? rateOf(value)! : 0,
          amountMinor: kind === 'amount' ? amountOf(value, currency)! : 0,
          currency: kind === 'amount' ? currency : '',
          periods: optional(periods),
          maxUses: optional(maxUses),
        })
        toast.success(tr('Saved the coupon {code}.', { code: saved.code }))
        await changed()
      }}
    >
      <TextField name="code" label={tr('Code')} autoComplete="off" description={tr('Letters, numbers and dashes. It is kept in capitals.')} />
      <SelectField name="kind" label={tr('Takes off')} options={[{ value: 'percent', label: msg('A percentage') }, { value: 'amount', label: msg('An amount') }]} />
      <TextField name="value" label={tr('How much')} inputMode="decimal" autoComplete="off" />
      <SelectField name="currency" label={tr('Currency')} options={(currencies.data ?? []).map((c) => ({ value: c.code, label: `${c.code} · ${c.name}` }))} />
      <TextField name="periods" label={tr('For how many invoices')} inputMode="numeric" autoComplete="off" description={tr('Empty for every invoice of the plan.')} />
      <TextField name="maxUses" label={tr('Most uses')} inputMode="numeric" autoComplete="off" description={tr('Empty for no limit.')} />
      <TextField name="validUntil" label={tr('Last day it can be given')} type="date" />
      <TextField name="description" label={tr('Description')} autoComplete="off" />
      <CheckboxField name="active" label={tr('Can be given')} />
    </FormDialog>
  )
}

function EditCoupon({ coupon, onOpenChange }: { coupon: Coupon | null; onOpenChange: (open: boolean) => void }) {
  const changed = useBillingChanged()
  return (
    <FormDialog
      open={coupon !== null}
      onOpenChange={onOpenChange}
      title={tr('Change {name}', { name: coupon?.code ?? '' })}
      description={tr('Subscriptions that have it keep it.')}
      schema={z.object(kept)}
      defaultValues={{
        description: coupon?.description ?? '', maxUses: coupon?.maxUses?.toString() ?? '', validUntil: coupon?.validUntil ?? '', active: coupon?.active ?? true,
      }}
      onSubmit={async (input) => {
        await billingAdminApi.saveCoupon(coupon!.id, {
          ...input, maxUses: optional(input.maxUses), code: coupon!.code, percentBps: coupon!.percentBps, amountMinor: coupon!.amountMinor,
          currency: coupon!.currency, periods: coupon!.periods,
        })
        toast.success(tr('Saved the coupon {code}.', { code: coupon!.code }))
        await changed()
      }}
    >
      <TextField name="description" label={tr('Description')} autoComplete="off" />
      <TextField name="maxUses" label={tr('Most uses')} inputMode="numeric" autoComplete="off" description={tr('Empty for no limit.')} />
      <TextField name="validUntil" label={tr('Last day it can be given')} type="date" />
      <CheckboxField name="active" label={tr('Can be given')} />
    </FormDialog>
  )
}

export default function CouponsPage() {
  const can = useCan()
  const { data, error, refetch } = useQuery({ queryKey: [billingKey, 'coupons'], queryFn: billingAdminApi.coupons })
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Coupon | null>(null)
  const details = (c: Coupon) =>
    [
      c.periods === null ? tr('Every invoice') : tr('The first {n} invoices', { n: c.periods }),
      c.maxUses === null ? count(c.uses, 'use') : tr('{used} of {limit} used', { used: c.uses, limit: c.maxUses }),
      c.validUntil && tr('Until {day}', { day: date(c.validUntil) }),
      c.description,
    ].filter(Boolean).join(' · ')
  return (
    <>
      <PageHeader
        title={tr('Coupons')}
        description={tr('Discounts given when a team is put on a plan.')}
        back={{ to: '/admin/billing', label: tr('Billing') }}
        actions={can(billingMay.createPlans) && <Button onClick={() => setAdding(true)}><PlusIcon />{tr('Add coupon')}</Button>}
      />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-64" />
      ) : (
        <Card>
          <CardContent>
            <SettingsPanel title={tr('All coupons')}>
              {data.length === 0 && <p className="py-5 text-muted-foreground">{tr('No coupons yet.')}</p>}
              {data.map((c) => (
                <SettingRow
                  key={c.id}
                  title={c.code}
                  description={details(c)}
                  tag={c.active ? undefined : <Status tone="plain">{tr('Withdrawn')}</Status>}
                  value={discountOf(c)}
                >
                  {can(billingMay.updatePlans) && <RowButton aria-label={tr('Edit {name}', { name: c.code })} onClick={() => setEditing(c)}>{tr('Edit')}</RowButton>}
                </SettingRow>
              ))}
            </SettingsPanel>
          </CardContent>
        </Card>
      )}
      <NewCoupon open={adding} onOpenChange={setAdding} />
      <EditCoupon key={editing?.id ?? 'none'} coupon={editing} onOpenChange={(open) => !open && setEditing(null)} />
    </>
  )
}
