// What invoices start from: the currency, the days to pay, the tax and who they are from.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useWatch } from 'react-hook-form'

import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { FormPage, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { messageOf } from '@/lib/format'
import { percentOf, rateOf } from '@/lib/money'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type BillingSettingsNow, type CurrencyChoice, billingAdminApi } from './api'
import { LimitFields, limitRule, limitValues, limitsFrom } from './limit-fields'
import { billingKey, limitNames, providerName, useCurrencies, useGstStates } from './model'

const settingsKey = [billingKey, 'settings']
export const useBillingSettings = (enabled = true) => useQuery({ queryKey: settingsKey, queryFn: billingAdminApi.settings, enabled })

const text = (most: number) => z.string().trim().max(most, { error: () => tr('Use at most {most} characters.', { most }) })

const rules = z.object({
  currency: z.string(),
  dueDays: z.string().refine((v) => /^\d{1,3}$/.test(v) && Number(v) <= 365, msg('Choose from 0 to 365 days.')),
  tax: z.object({
    label: text(30),
    rateBps: z.string().refine((v) => rateOf(v) !== null, msg('A percentage from 0 to 100, with at most 2 decimal places.')),
    mode: z.enum(['single', 'gst']),
    sac: z.string().trim().refine((v) => v === '' || /^\d{4,8}$/.test(v), msg('Enter a code of 4 to 8 digits, or leave this empty.')),
    exportNote: text(300),
  }),
  seller: z.object({ name: text(100), address: text(300), taxId: text(50), state: z.string() }),
  freeLimits: z.object(Object.fromEntries(Object.keys(limitNames).map((what) => [what, limitRule(what)]))),
})

/** Whether money can be taken online. It is set up where the server runs, not here. */
function OnlinePayments({ online }: { online: BillingSettingsNow['online'] }) {
  return (
    <Card>
      <CardContent className="grid gap-2 text-sm">
        <h2 className="text-base font-semibold">{tr('Online payments')}</h2>
        {online.provider ? (
          <>
            <p>{tr('Invoices can be paid through {provider}.', { provider: providerName(online.provider) })}</p>
            <p className="text-muted-foreground">{tr('Give the provider this address for its webhooks:')}</p>
            <code className="rounded-lg bg-muted p-2 font-mono text-xs break-all select-all">{online.callbackUrl}</code>
          </>
        ) : (
          <p className="text-muted-foreground">{tr('Not set up. Whoever runs the application adds the provider’s keys to the server’s settings.')}</p>
        )}
      </CardContent>
    </Card>
  )
}

/** What only India's GST asks: shown while it is chosen. */
function GstFields({ states }: { states: { code: string; name: string }[] }) {
  const mode = useWatch({ name: 'tax.mode' })
  if (mode !== 'gst') return null
  return (
    <>
      <SelectField
        name="seller.state"
        label={tr('State you are registered in')}
        options={states.map((s) => ({ value: s.code, label: `${s.code} · ${tr(s.name)}` }))}
        description={tr('Teams there pay CGST and SGST; elsewhere in India IGST; abroad none.')}
      />
      <TextField name="tax.sac" label={tr('SAC code')} inputMode="numeric" description={tr('Of the service sold; printed on invoices.')} />
      <TextAreaField name="tax.exportNote" label={tr('Note on supplies abroad')} rows={2} description={tr('Such as the declaration your accountant gives for exports.')} />
    </>
  )
}

function Form({ settings, currencies, states }: { settings: BillingSettingsNow; currencies: CurrencyChoice[]; states: { code: string; name: string }[] }) {
  const client = useQueryClient()
  const mayChange = useCan()(may.updateSettings)
  return (
    <FormPage
      title={tr('Billing settings')}
      description={mayChange ? tr('Invoices already issued keep what they say.') : tr('You can look at these settings, not change them.')}
      back={{ to: '/admin/billing', label: tr('Billing') }}
      readOnly={!mayChange}
      schema={rules}
      aside={<OnlinePayments online={settings.online} />}
      defaultValues={{
        freeLimits: limitValues(settings.freeLimits),
        currency: settings.currency,
        dueDays: String(settings.dueDays),
        tax: {
          label: settings.tax.label, rateBps: percentOf(settings.tax.rateBps), mode: settings.tax.mode === 'gst' ? ('gst' as const) : ('single' as const),
          sac: settings.tax.sac, exportNote: settings.tax.exportNote,
        },
        seller: { name: settings.seller.name, address: settings.seller.address ?? '', taxId: settings.seller.taxId ?? '', state: settings.seller.state ?? '' },
      }}
      onSubmit={async (input) => {
        const saved = await billingAdminApi.saveSettings({
          ...input,
          dueDays: Number(input.dueDays),
          freeLimits: limitsFrom(input.freeLimits),
          tax: { ...input.tax, rateBps: rateOf(input.tax.rateBps)! },
        })
        client.setQueryData(settingsKey, saved)
        toast.success(tr('The billing settings are saved.'))
      }}
    >
      <SelectField name="currency" label={tr('Usual currency')} options={currencies.map((c) => ({ value: c.code, label: `${c.code} · ${c.name}` }))} />
      <TextField name="dueDays" label={tr('Days to pay')} inputMode="numeric" description={tr('From the day an invoice is issued.')} />
      <SelectField
        name="tax.mode"
        label={tr('How tax is worked out')}
        options={[{ value: 'single', label: msg('One rate on every invoice') }, { value: 'gst', label: msg('India’s GST, by where the team is') }]}
        description={tr('Have an accountant check what your invoices must charge and say.')}
      />
      <TextField name="tax.label" label={tr('Tax name')} description={tr('Such as VAT or GST. Under India’s GST it is always GST.')} />
      <TextField name="tax.rateBps" label={tr('Tax rate (%)')} inputMode="decimal" description={tr('0 for no tax.')} />
      <GstFields states={states} />
      <TextField name="seller.name" label={tr('Seller name')} description={tr('Left empty, the name of the installation is used.')} />
      <TextAreaField name="seller.address" label={tr('Seller address')} rows={3} />
      <TextField name="seller.taxId" label={tr('Seller tax ID')} />
      <LimitFields name="freeLimits" title={tr('Teams on no plan')} />
    </FormPage>
  )
}

export default function BillingSettingsPage() {
  const settings = useBillingSettings()
  const currencies = useCurrencies()
  const states = useGstStates()
  const error = settings.error ?? currencies.error ?? states.error
  if (!settings.data || !currencies.data || !states.data) {
    return (
      <>
        <PageHeader title={tr('Billing settings')} back={{ to: '/admin/billing', label: tr('Billing') }} />
        {error ? <Problem retry={() => { void settings.refetch(); void currencies.refetch(); void states.refetch() }}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return <Form key={JSON.stringify(settings.data)} settings={settings.data} currencies={currencies.data} states={states.data} />
}
