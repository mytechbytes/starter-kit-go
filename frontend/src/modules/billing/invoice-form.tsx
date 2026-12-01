// Writing an invoice, and rewriting it while it is a draft.
import { PlusIcon, Trash2Icon } from 'lucide-react'
import { useFieldArray, useFormContext, useWatch } from 'react-hook-form'
import { useNavigate, useParams } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { FormPage, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { FieldError } from '@/components/ui/field'
import { Skeleton } from '@/components/ui/skeleton'
import { messageOf } from '@/lib/format'
import { amountHint, amountOf, money, percentOf, plainAmount, rateOf } from '@/lib/money'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { useInvoice } from './admin-invoice-page'
import { invoicePath } from './admin-pages'
import { type BillingSettings, type CurrencyChoice, type InvoiceDetail, billingAdminApi } from './api'
import { useBillingChanged, useCurrencies } from './model'
import { useBillingSettings } from './settings-page'
import { TeamField } from './team-field'

const line = z.object({
  description: z.string().trim().min(1, msg('Describe the line.')).max(200, msg('Use at most 200 characters.')),
  quantity: z.string().trim().regex(/^([1-9]\d{0,4}|100000)$/, msg('A whole number from 1 to 100,000.')),
  unitAmountMinor: z.string(),
})

const rules = z
  .object({
    teamId: z.string().min(1, msg('Choose a team.')),
    currency: z.string().min(1, msg('Choose a currency.')),
    items: z.array(line).min(1, msg('Add at least one line.')).max(100, msg('Use at most 100 lines.')),
    taxLabel: z.string().trim().max(30, msg('Use at most 30 characters.')),
    taxRateBps: z.string().refine((v) => rateOf(v) !== null, msg('A percentage from 0 to 100, with at most 2 decimal places.')),
    dueOn: z.string(),
    notes: z.string().trim().max(1000, msg('Use at most 1,000 characters.')),
  })
  .superRefine((invoice, ctx) => {
    // What an amount may look like depends on the currency.
    invoice.items.forEach((item, i) => {
      if (amountOf(item.unitAmountMinor, invoice.currency) === null) {
        ctx.addIssue({ code: 'custom', path: ['items', i, 'unitAmountMinor'], message: amountHint(invoice.currency) })
      }
    })
  })

type Values = z.input<typeof rules>

const emptyLine = { description: '', quantity: '1', unitAmountMinor: '' }

function Lines() {
  const { control, getFieldState, formState } = useFormContext<Values>()
  const { fields, append, remove } = useFieldArray({ control, name: 'items' })
  const { error } = getFieldState('items', formState)
  return (
    <fieldset className="grid gap-3">
      <legend className="pb-2 font-medium">{tr('Lines')}</legend>
      {fields.map((field, i) => (
        <div key={field.id} role="group" aria-label={tr('Line {value}', { value: i + 1 })} className="grid items-start gap-3 rounded-lg border p-3 sm:grid-cols-[minmax(0,1fr)_6rem_9rem_auto]">
          <TextField name={`items.${i}.description`} label={tr('Description')} autoComplete="off" />
          <TextField name={`items.${i}.quantity`} label={tr('Quantity')} inputMode="numeric" autoComplete="off" />
          <TextField name={`items.${i}.unitAmountMinor`} label={tr('Unit price')} inputMode="decimal" autoComplete="off" />
          <Button type="button" variant="ghost" size="icon" className="self-end justify-self-end sm:mt-6 sm:self-start" aria-label={tr('Remove line {value}', { value: i + 1 })} disabled={fields.length === 1} onClick={() => remove(i)}>
            <Trash2Icon />
          </Button>
        </div>
      ))}
      {/* A refusal about the lines as a whole, such as a total too large. */}
      <FieldError errors={[error?.root ?? (error?.message ? error : undefined)]} />
      <Button type="button" variant="outline" className="justify-self-start" disabled={fields.length >= 100} onClick={() => append(emptyLine)}>
        <PlusIcon />{tr('Add line')}</Button>
    </fieldset>
  )
}

/** What the invoice comes to as written. The server adds it up again, and its sum is the one that counts. */
function Sums() {
  const { control } = useFormContext<Values>()
  const [items, currency, rate] = useWatch({ control, name: ['items', 'currency', 'taxRateBps'] })
  let subtotal = 0n
  for (const item of items) {
    const unit = amountOf(item.unitAmountMinor, currency)
    if (unit === null || !/^\d+$/.test(item.quantity.trim())) return null
    subtotal += BigInt(unit) * BigInt(item.quantity.trim())
  }
  const tax = (subtotal * BigInt(rateOf(rate) ?? 0) + 5000n) / 10_000n
  return (
    <p role="status" className="text-right">
      {tr('Subtotal {subtotal} · Tax {tax} ·', { subtotal: money(Number(subtotal), currency), tax: money(Number(tax), currency) })}{' '}
      <strong>{tr('Total {amount}', { amount: money(Number(subtotal + tax), currency) })}</strong>
    </p>
  )
}

function InvoiceForm({ invoice, settings, currencies }: { invoice?: InvoiceDetail; settings?: BillingSettings; currencies: CurrencyChoice[] }) {
  const navigate = useNavigate()
  const changed = useBillingChanged()
  const defaults: Values = invoice
    ? {
        teamId: invoice.teamId,
        currency: invoice.currency,
        items: invoice.items.map((i) => ({
          description: i.description,
          quantity: String(i.quantity),
          unitAmountMinor: plainAmount(i.unitAmountMinor, invoice.currency),
        })),
        taxLabel: invoice.taxLabel,
        taxRateBps: percentOf(invoice.taxRateBps),
        dueOn: invoice.dueOn ?? '',
        notes: invoice.notes,
      }
    : {
        teamId: '',
        currency: settings?.currency ?? 'USD',
        items: [emptyLine],
        taxLabel: settings?.tax.label ?? tr('Tax'),
        taxRateBps: percentOf(settings?.tax.rateBps ?? 0),
        dueOn: '',
        notes: '',
      }
  return (
    <FormPage
      title={invoice ? tr('Edit draft invoice') : tr('New invoice')}
      description={invoice ? invoice.teamName : tr('It is saved as a draft. The team sees it once you issue it.')}
      back={invoice ? { to: invoicePath(invoice.id), label: tr('The draft') } : { to: '/admin/billing/invoices', label: tr('Invoices') }}
      submitLabel={invoice ? tr('Save draft') : tr('Create draft')}
      schema={rules}
      defaultValues={defaults}
      onSubmit={async (input) => {
        const body = {
          ...input,
          items: input.items.map((i) => ({
            description: i.description,
            quantity: Number(i.quantity),
            unitAmountMinor: amountOf(i.unitAmountMinor, input.currency)!,
          })),
          taxRateBps: rateOf(input.taxRateBps)!,
        }
        const saved = invoice ? await billingAdminApi.saveInvoice(invoice.id, body) : await billingAdminApi.createInvoice(body)
        toast.success(tr('The draft is saved.'))
        await changed()
        navigate(invoicePath(saved.id))
      }}
    >
      {!invoice && <TeamField />}
      <SelectField name="currency" label={tr('Currency')} options={currencies.map((c) => ({ value: c.code, label: `${c.code} · ${c.name}` }))} />
      <Lines />
      <div className="grid gap-3 sm:grid-cols-2">
        <TextField name="taxLabel" label={tr('Tax name')} autoComplete="off" />
        <TextField name="taxRateBps" label={tr('Tax rate (%)')} inputMode="decimal" autoComplete="off" />
      </div>
      <Sums />
      <TextField name="dueOn" label={tr('Due date')} type="date" description={tr('Left empty, it is set when the invoice is issued.')} />
      <TextAreaField name="notes" label={tr('Notes')} description={tr('Shown on the invoice.')} rows={3} />
    </FormPage>
  )
}

export function NewInvoicePage() {
  const can = useCan()
  const currencies = useCurrencies()
  // Someone who may not see the settings starts from plain ones.
  const mayRead = can(may.viewSettings)
  const settings = useBillingSettings(mayRead)
  const error = currencies.error ?? settings.error
  if (!currencies.data || (mayRead && !settings.data)) {
    return (
      <>
        <PageHeader title={tr('New invoice')} back={{ to: '/admin/billing/invoices', label: tr('Invoices') }} />
        {error ? <Problem retry={() => { void currencies.refetch(); void settings.refetch() }}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return <InvoiceForm settings={settings.data} currencies={currencies.data} />
}

export function EditInvoicePage() {
  const { invoiceId = '' } = useParams()
  const invoice = useInvoice(invoiceId)
  const currencies = useCurrencies()
  const error = invoice.error ?? currencies.error
  if (!invoice.data || !currencies.data || invoice.data.status !== 'draft') {
    return (
      <>
        <PageHeader title={tr('Edit invoice')} back={{ to: invoicePath(invoiceId), label: tr('The invoice') }} />
        {error ? (
          <Problem retry={() => void invoice.refetch()}>{messageOf(error)}</Problem>
        ) : invoice.data && invoice.data.status !== 'draft' ? (
          <Problem>{tr('Only a draft can be changed. Cancel this invoice and write another.')}</Problem>
        ) : (
          <Skeleton className="h-96" />
        )}
      </>
    )
  }
  return <InvoiceForm key={invoice.data.id} invoice={invoice.data} currencies={currencies.data} />
}
