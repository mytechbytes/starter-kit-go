// What administrators do with money: record it, say what became of what was awaited, give it back and withdraw
// mistakes. The same actions serve the list of payments and the payments of one invoice.
import { BanIcon, CheckIcon, Undo2Icon, XIcon } from 'lucide-react'
import { useEffect, useState } from 'react'

import { useCan } from '@/auth/session'
import type { Action } from '@/components/app/actions'
import { FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { today } from '@/lib/format'
import { amountHint, amountOf, money, plainAmount } from '@/lib/money'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type InvoiceDetail, type Payment, billingAdminApi } from './api'
import { isOnline, useBillingChanged } from './model'
import { billingMay } from './permissions'

export const amountRule = (currency: string) =>
  z.string().refine((text) => (amountOf(text, currency) ?? 0) > 0, tr('Enter an amount above zero. {value}', { value: amountHint(currency) }))

const dayRule = z.string().min(1, msg('Choose the day.'))
const reference = z.string().trim().max(100, msg('Use at most 100 characters.'))
const notes = z.string().trim().max(1000, msg('Use at most 1,000 characters.'))

/** A key for one record of money: made when its form opens, so that sending it twice records it once. */
function useKey(open: boolean) {
  const [key, setKey] = useState('')
  useEffect(() => {
    if (open) setKey(crypto.randomUUID())
  }, [open])
  return key
}

export function RecordDialog({ invoice, open, onOpenChange }: { invoice: InvoiceDetail; open: boolean; onOpenChange: (open: boolean) => void }) {
  const changed = useBillingChanged()
  const key = useKey(open)
  const left = invoice.outstandingMinor - invoice.pendingMinor
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={tr('Record a cash payment')}
      description={tr('{amount} is left to pay on {number}.', { amount: money(left, invoice.currency), number: invoice.number ?? '' })}
      submitLabel={tr('Record payment')}
      schema={z.object({ amountMinor: amountRule(invoice.currency), status: z.enum(['paid', 'pending']), paidOn: dayRule, reference, notes })}
      defaultValues={{ amountMinor: plainAmount(left, invoice.currency), status: 'paid' as const, paidOn: today(), reference: '', notes: '' }}
      onSubmit={async (input) => {
        const recorded = await billingAdminApi.record(invoice.id, {
          ...input,
          amountMinor: amountOf(input.amountMinor, invoice.currency)!,
          currency: invoice.currency,
          idempotencyKey: key,
        })
        toast.success(tr('Recorded {amount}.', { amount: money(recorded.amountMinor, recorded.currency) }))
        await changed()
      }}
    >
      <TextField name="amountMinor" label={tr('Amount ({currency})', { currency: invoice.currency })} inputMode="decimal" autoComplete="off" />
      <SelectField
        name="status"
        label={tr('The money is')}
        options={[{ value: 'paid', label: tr('Received') }, { value: 'pending', label: tr('Promised, not yet received') }]}
      />
      <TextField name="paidOn" label={tr('Date')} type="date" />
      <TextField name="reference" label={tr('Reference number')} description={tr('Such as the number on the receipt.')} autoComplete="off" />
      <TextAreaField name="notes" label={tr('Notes')} description={tr('The team does not see these.')} rows={2} />
    </FormDialog>
  )
}

function RefundDialog({ payment, onClose }: { payment: Payment | null; onClose: () => void }) {
  const changed = useBillingChanged()
  const key = useKey(payment !== null)
  const currency = payment?.currency ?? 'USD'
  const left = payment ? payment.amountMinor - payment.refundedMinor : 0
  // Money paid online goes back the same way: the provider is asked, on the day it is asked.
  const online = payment !== null && isOnline(payment)
  return (
    <FormDialog
      // The form takes its starting values when it opens.
      key={payment?.id ?? 'none'}
      open={payment !== null}
      onOpenChange={(open) => !open && onClose()}
      title={online ? tr('Refund online') : tr('Record a refund')}
      description={
        online
          ? tr('Up to {amount} can be given back. The payment provider is asked to return it to the payer, which cannot be undone.', { amount: money(left, currency) })
          : tr('Up to {amount} of this payment can be given back. The invoice does not become owed again: to undo a mistake, cancel the record instead.', { amount: money(left, currency) })
      }
      submitLabel={online ? tr('Refund') : tr('Record refund')}
      destructive
      schema={z.object({ amountMinor: amountRule(currency), paidOn: dayRule, reference, notes })}
      defaultValues={{ amountMinor: plainAmount(left, currency), paidOn: today(), reference: '', notes: '' }}
      onSubmit={async (input) => {
        const refund = await billingAdminApi.refund(payment!.id, { ...input, amountMinor: amountOf(input.amountMinor, currency)!, idempotencyKey: key })
        const said = { amount: money(refund.amountMinor, refund.currency) }
        if (refund.status === 'failed') toast.error(tr('The payment provider could not make this refund.'))
        else if (refund.status === 'pending') toast.success(tr('{amount} is on its way back.', said))
        else toast.success(tr('Recorded {amount} given back.', said))
        await changed()
      }}
    >
      <TextField name="amountMinor" label={tr('Amount ({currency})', { currency })} inputMode="decimal" autoComplete="off" />
      {!online && <TextField name="paidOn" label={tr('Date')} type="date" />}
      {!online && <TextField name="reference" label={tr('Reference number')} autoComplete="off" />}
      <TextAreaField name="notes" label={tr('Notes')} description={tr('The team does not see these.')} rows={2} />
    </FormDialog>
  )
}

function CancelDialog({ payment, onClose }: { payment: Payment | null; onClose: () => void }) {
  const changed = useBillingChanged()
  return (
    <FormDialog
      open={payment !== null}
      onOpenChange={(open) => !open && onClose()}
      title={tr('Cancel this record?')}
      description={tr('For a record made in error. It stays in the history and is no longer counted.')}
      submitLabel={tr('Cancel record')}
      destructive
      schema={z.object({ reason: z.string().trim().min(1, msg('Say why.')).max(300, msg('Use at most 300 characters.')) })}
      defaultValues={{ reason: '' }}
      onSubmit={async (input) => {
        await billingAdminApi.cancelPayment(payment!.id, input.reason)
        toast.success(tr('The record is cancelled.'))
        await changed()
      }}
    >
      <TextField name="reason" label={tr('Reason')} autoComplete="off" />
    </FormDialog>
  )
}

/** The actions on a record of money, and the dialogs they open: put `dialogs` somewhere on the page. */
export function usePaymentActions() {
  const can = useCan()
  const changed = useBillingChanged()
  const [refunding, setRefunding] = useState<Payment | null>(null)
  const [cancelling, setCancelling] = useState<Payment | null>(null)
  const settle = (status: 'paid' | 'failed') => async ([p]: Payment[]) => {
    try {
      await billingAdminApi.settle(p.id, status)
    } finally {
      await changed()
    }
  }
  const actions: Action<Payment>[] = can(billingMay.updatePayments)
    ? [
        {
          id: 'received',
          label: tr('Mark as received'),
          icon: CheckIcon,
          // What moves online is the provider's to say.
          available: (p) => p.status === 'pending' && !isOnline(p),
          confirm: ([p]) => ({ title: tr('Has the money been received?'), description: tr('{amount} for {invoiceNumber}.', { amount: money(p.amountMinor, p.currency), invoiceNumber: p.invoiceNumber }), action: tr('Mark as received') }),
          run: settle('paid'),
          done: () => tr('The payment is received.'),
        },
        {
          id: 'failed',
          label: tr('Mark as failed'),
          icon: XIcon,
          destructive: true,
          available: (p) => p.status === 'pending' && !isOnline(p),
          confirm: ([p]) => ({ title: tr('Will the money not come?'), description: tr('{amount} for {invoiceNumber} is no longer awaited.', { amount: money(p.amountMinor, p.currency), invoiceNumber: p.invoiceNumber }), action: tr('Mark as failed') }),
          run: settle('failed'),
          done: () => tr('The payment is marked as failed.'),
        },
        {
          id: 'refund',
          label: tr('Record a refund'),
          icon: Undo2Icon,
          available: (p) => !isOnline(p) && p.kind === 'payment' && p.status === 'paid',
          run: ([p]) => setRefunding(p),
        },
        {
          id: 'refund-online',
          label: tr('Refund online'),
          icon: Undo2Icon,
          available: (p) => isOnline(p) && p.kind === 'payment' && p.status === 'paid',
          run: ([p]) => setRefunding(p),
        },
        {
          id: 'cancel',
          label: tr('Cancel record'),
          icon: BanIcon,
          destructive: true,
          // A payment with money given back from it is cancelled after its refunds.
          available: (p) => !isOnline(p) && (p.status === 'pending' || p.status === 'paid') && p.refundedMinor === 0,
          run: ([p]) => setCancelling(p),
        },
      ]
    : []
  const dialogs = (
    <>
      <RefundDialog payment={refunding} onClose={() => setRefunding(null)} />
      <CancelDialog payment={cancelling} onClose={() => setCancelling(null)} />
    </>
  )
  return { actions, dialogs, mayRecord: can(billingMay.createPayments) }
}
