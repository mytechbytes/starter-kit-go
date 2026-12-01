// The plans teams can be put on.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'

import { useCan } from '@/auth/session'
import { CheckboxField, FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { RowButton } from '@/features/settings/edit-value'
import { count, messageOf } from '@/lib/format'
import { amountHint, amountOf, plainAmount } from '@/lib/money'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Plan, billingAdminApi } from './api'
import { LimitFields, limitRule, limitValues, limitsFrom } from './limit-fields'
import { billingKey, intervalNames, limitNames, limitsOf, priceOf, useBillingChanged, useCurrencies } from './model'
import { billingMay } from './permissions'

export const usePlans = (enabled = true) => useQuery({ queryKey: [billingKey, 'plans'], queryFn: billingAdminApi.plans, enabled })

const rules = z
  .object({
    name: z.string().trim().min(1, msg('Enter a name.')).max(60, msg('Use at most 60 characters.')),
    code: z.string().trim().regex(/^[a-z0-9]+(-[a-z0-9]+)*$/, msg('Use small letters, numbers and single dashes.')).max(40, msg('Use at most 40 characters.')),
    description: z.string().trim().max(500, msg('Use at most 500 characters.')),
    priceMinor: z.string(),
    currency: z.string().min(1, msg('Choose a currency.')),
    interval: z.enum(['month', 'year', 'once']),
    features: z.string(),
    trialDays: z.string().trim().refine((v) => v === '' || (/^\d{1,3}$/.test(v) && Number(v) <= 365), msg('Choose from 0 to 365 days.')),
    limits: z.object(Object.fromEntries(Object.keys(limitNames).map((what) => [what, limitRule(what)]))),
    active: z.boolean(),
  })
  .superRefine((plan, ctx) => {
    if (amountOf(plan.priceMinor, plan.currency) === null) {
      ctx.addIssue({ code: 'custom', path: ['priceMinor'], message: amountHint(plan.currency) })
    }
  })

/** Adds a plan, or changes the one given. */
function PlanDialog({ plan, open, onOpenChange }: { plan?: Plan; open: boolean; onOpenChange: (open: boolean) => void }) {
  const changed = useBillingChanged()
  const currencies = useCurrencies(open)
  return (
    <FormDialog
      open={open && currencies.data !== undefined}
      onOpenChange={onOpenChange}
      title={plan ? tr('Change {name}', { name: plan.name }) : tr('Add plan')}
      description={plan ? tr('Teams already on it keep the price they have.') : tr('A plan with a price of 0 is free.')}
      submitLabel={plan ? tr('Save') : tr('Add plan')}
      schema={rules}
      defaultValues={{
        name: plan?.name ?? '',
        code: plan?.code ?? '',
        description: plan?.description ?? '',
        priceMinor: plan ? plainAmount(plan.priceMinor, plan.currency) : '',
        currency: plan?.currency ?? 'USD',
        interval: plan?.interval ?? ('month' as const),
        features: plan?.features.join('\n') ?? '',
        trialDays: plan?.trialDays ? String(plan.trialDays) : '',
        limits: limitValues(plan?.limits),
        active: plan?.active ?? true,
      }}
      onSubmit={async (input) => {
        const body = {
          ...input,
          priceMinor: amountOf(input.priceMinor, input.currency)!,
          features: input.features.split('\n').map((f) => f.trim()).filter(Boolean),
          limits: limitsFrom(input.limits),
          trialDays: Number(input.trialDays || 0),
        }
        const saved = plan ? await billingAdminApi.savePlan(plan.id, body) : await billingAdminApi.createPlan(body)
        toast.success(tr('Saved the plan {name}.', { name: saved.name }))
        await changed()
      }}
    >
      <TextField name="name" label={tr('Name')} autoComplete="off" />
      <TextField name="code" label={tr('Code')} autoComplete="off" readOnly={plan !== undefined} description={tr('A short name for programs. It cannot change.')} />
      <TextField name="description" label={tr('Description')} autoComplete="off" />
      <TextField name="priceMinor" label={tr('Price')} inputMode="decimal" autoComplete="off" />
      <SelectField name="currency" label={tr('Currency')} options={(currencies.data ?? []).map((c) => ({ value: c.code, label: `${c.code} · ${c.name}` }))} />
      <SelectField name="interval" label={tr('Billed')} options={(['month', 'year', 'once'] as const).map((value) => ({ value, label: intervalNames[value] }))} />
      <TextField name="trialDays" label={tr('Free trial (days)')} inputMode="numeric" autoComplete="off" description={tr('Empty for none. A team gets one trial, with its first plan.')} />
      <TextAreaField name="features" label={tr('What it includes')} description={tr('One on each line.')} rows={3} />
      <LimitFields name="limits" />
      <CheckboxField name="active" label={tr('On offer to teams')} />
    </FormDialog>
  )
}

export default function PlansPage() {
  const can = useCan()
  const { data, error, refetch } = usePlans()
  const [editing, setEditing] = useState<Plan | undefined>()
  const [open, setOpen] = useState(false)
  const edit = (plan?: Plan) => {
    setEditing(plan)
    setOpen(true)
  }
  return (
    <>
      <PageHeader
        title={tr('Plans')}
        description={tr('What teams can be put on.')}
        back={{ to: '/admin/billing', label: tr('Billing') }}
        actions={
          can(billingMay.createPlans) && (
            <Button onClick={() => edit()}>
              <PlusIcon />{tr('Add plan')}</Button>
          )
        }
      />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-64" />
      ) : (
        <Card>
          <CardContent>
            <SettingsPanel title={tr('All plans')}>
              {data.length === 0 && <p className="py-5 text-muted-foreground">{tr('No plans yet.')}</p>}
              {data.map((plan) => (
                <SettingRow
                  key={plan.id}
                  title={plan.name}
                  description={[count(plan.subscribers, 'team'), plan.trialDays > 0 && tr('Free for {n} days', { n: plan.trialDays }), plan.description, limitsOf(plan.limits)].filter(Boolean).join(' · ')}
                  tag={plan.active ? undefined : <Status tone="plain">{tr('Not on offer')}</Status>}
                  value={priceOf(plan)}
                >
                  {can(billingMay.updatePlans) && <RowButton aria-label={tr('Edit {name}', { name: plan.name })} onClick={() => edit(plan)}>{tr('Edit')}</RowButton>}
                </SettingRow>
              ))}
            </SettingsPanel>
          </CardContent>
        </Card>
      )}
      {/* Keyed, so that the form starts from the plan chosen. */}
      <PlanDialog key={editing?.id ?? 'new'} plan={editing} open={open} onOpenChange={setOpen} />
    </>
  )
}
