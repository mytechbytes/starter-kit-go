// What the screens of billing share: how things stand, how they are written, and the lists both sides show.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertCircleIcon, BanknoteIcon, HourglassIcon } from 'lucide-react'
import { Link } from 'react-router-dom'

import type { Column, Filter } from '@/components/app/list'
import { Status } from '@/components/app/page'
import { StatCard } from '@/components/dashboard/stat-card'
import { longDay } from '@/lib/format'
import { money, percentOf } from '@/lib/money'
import { msg, tr } from '@/lib/i18n'

import { type Balance, type Invoice, type Payment, type Plan, type PlanInterval, billingApi } from './api'

/** Everything about billing is cached under a name that starts with this. */
export const billingKey = 'billing'

/** After a change to anything in billing: it is all read again, since one record moves another. */
export function useBillingChanged() {
  const client = useQueryClient()
  return () => client.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith(billingKey) })
}

export const useCurrencies = (enabled = true) =>
  useQuery({ queryKey: [billingKey, 'currencies'], queryFn: billingApi.currencies, staleTime: Infinity, enabled })

export const useGstStates = (enabled = true) =>
  useQuery({ queryKey: [billingKey, 'states'], queryFn: billingApi.states, staleTime: Infinity, enabled })

/** A day as billing writes it, or a dash. */
export const date = (day: string | null | undefined) => (day ? longDay(day) : '—')

export const intervalNames: Record<PlanInterval, string> = { month: msg('Every month'), year: msg('Every year'), once: msg('Once') }

const priced: Record<PlanInterval, string> = { month: msg('{price} a month'), year: msg('{price} a year'), once: msg('{price} once') }

/** "USD 49.00 a month", "USD 20.00 once", "Free". */
export function priceOf(plan: Pick<Plan, 'priceMinor' | 'currency' | 'interval'>) {
  if (plan.priceMinor === 0) return tr('Free')
  return tr(priced[plan.interval], { price: money(plan.priceMinor, plan.currency) })
}

export const invoiceStanding = {
  draft: ['plain', msg('Draft')],
  pending: ['info', msg('Unpaid')],
  partially_paid: ['warn', msg('Partly paid')],
  paid: ['good', msg('Paid')],
  refunded: ['plain', msg('Refunded')],
  cancelled: ['plain', msg('Cancelled')],
  overdue: ['bad', msg('Overdue')],
} as const

export function InvoiceStanding({ invoice }: { invoice: Pick<Invoice, 'status' | 'overdue'> }) {
  const [tone, label] = invoiceStanding[invoice.overdue ? 'overdue' : invoice.status]
  return <Status tone={tone}>{label}</Status>
}

const paymentStanding = {
  pending: ['info', msg('Awaited')],
  paid: ['good', msg('Received')],
  failed: ['bad', msg('Failed')],
  refunded: ['plain', msg('Refunded')],
  cancelled: ['plain', msg('Cancelled')],
} as const

export function PaymentStanding({ payment }: { payment: Pick<Payment, 'status' | 'kind' | 'refundedMinor' | 'currency'> }) {
  const [tone, label] = paymentStanding[payment.status]
  const partly = payment.kind === 'payment' && payment.status === 'paid' && payment.refundedMinor > 0
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      {/* A refund that was made reads as made, not as money received. */}
      <Status tone={tone}>{payment.kind === 'refund' && payment.status === 'paid' ? tr('Given back') : label}</Status>
      {partly && <span className="text-muted-foreground">{tr('{amount} given back', { amount: money(payment.refundedMinor, payment.currency) })}</span>}
    </span>
  )
}

const options = (standing: Record<string, readonly [string, string]>, values: string[]) =>
  values.map((value) => ({ value, label: standing[value][1] }))

export const invoiceFilter = (drafts: boolean): Filter => ({
  name: 'status',
  label: tr('Status'),
  options: options(invoiceStanding, [...(drafts ? ['draft'] : []), 'pending', 'partially_paid', 'overdue', 'paid', 'refunded', 'cancelled']),
})

export const paymentFilters: Filter[] = [
  { name: 'status', label: msg('Status'), options: options(paymentStanding, ['pending', 'paid', 'failed', 'refunded', 'cancelled']) },
  { name: 'kind', label: msg('Kind'), options: [{ value: 'payment', label: msg('Payments') }, { value: 'refund', label: msg('Refunds') }] },
]

export const amount = (minor: number, currency: string) => <span className="whitespace-nowrap tabular-nums">{money(minor, currency)}</span>

const linkClass = 'font-medium text-primary-strong hover:underline'

/** The columns of a list of invoices. `to` is where one is looked at; `team` shows whose each is. */
export function invoiceColumns(to: (i: Invoice) => string, team = false): Column<Invoice>[] {
  return [
    {
      id: 'number',
      label: tr('Number'),
      sortable: true,
      always: true,
      cell: (i) => <Link to={to(i)} className={linkClass}>{i.number ?? tr('Draft')}</Link>,
    },
    ...(team ? [{ id: 'team', label: tr('Team'), sortable: true, cell: (i: Invoice) => i.teamName }] : []),
    { id: 'status', label: tr('Status'), cell: (i) => <InvoiceStanding invoice={i} /> },
    { id: 'total', label: tr('Total'), sortable: true, cell: (i) => amount(i.totalMinor, i.currency) },
    { id: 'outstanding', label: tr('To pay'), cell: (i) => amount(i.outstandingMinor, i.currency) },
    { id: 'createdAt', label: tr('Issued'), sortable: true, cell: (i) => date(i.issuedAt?.slice(0, 10)) },
    { id: 'dueOn', label: tr('Due'), sortable: true, cell: (i) => date(i.dueOn) },
  ]
}

/** "50% off" or "INR 100.00 off", for a coupon or a subscription that has one. */
export const discountOf = (d: { percentBps: number; amountMinor: number; currency: string }) =>
  d.percentBps > 0 ? tr('{percent}% off', { percent: percentOf(d.percentBps) }) : tr('{amount} off', { amount: money(d.amountMinor, d.currency) })

/** A payment provider as it calls itself. */
export const providerName = (provider: string) => (provider === 'razorpay' ? 'Razorpay' : provider)

/** Whether money moved through a payment provider, and not in cash. */
export const isOnline = (p: Pick<Payment, 'provider'>) => p.provider !== 'cash'

export const kindOf = (p: Pick<Payment, 'kind' | 'provider'>) =>
  p.kind === 'refund' ? tr('Refund') : isOnline(p) ? tr('Online payment') : tr('Cash payment')

/** What a plan can limit, as the screens call it. */
export const limitNames: Record<string, string> = {
  members: msg('Members'),
  apiKeys: msg('API keys'),
  webhooks: msg('Webhooks'),
  roles: msg('Own roles'),
  storageMb: msg('Storage (MB)'),
  apiRequests: msg('API requests a month'),
}

/** "Members: 5 · API keys: 2", for the limits there are. */
export const limitsOf = (limits: Record<string, number>) =>
  Object.keys(limitNames)
    .filter((what) => limits[what] !== undefined)
    .map((what) => tr('{name}: up to {n}', { name: tr(limitNames[what]), n: limits[what] }))
    .join(' · ')

/** The columns of a list of payments and refunds. */
export function paymentColumns(to: (p: Payment) => string, team = false): Column<Payment>[] {
  return [
    { id: 'paidOn', label: tr('Date'), sortable: true, always: true, cell: (p) => date(p.paidOn) },
    ...(team ? [{ id: 'team', label: tr('Team'), sortable: true, cell: (p: Payment) => p.teamName }] : []),
    { id: 'invoice', label: tr('Invoice'), cell: (p) => <Link to={to(p)} className={linkClass}>{p.invoiceNumber}</Link> },
    { id: 'kind', label: tr('Kind'), cell: kindOf },
    { id: 'amount', label: tr('Amount'), sortable: true, cell: (p) => amount(p.amountMinor, p.currency) },
    { id: 'status', label: tr('Status'), cell: (p) => <PaymentStanding payment={p} /> },
    { id: 'reference', label: tr('Reference'), cell: (p) => p.reference || '—' },
  ]
}

/** What is owed, what of it is late and what came in, each currency apart: they are never added together. */
export function Balances({ balances, received, currency = 'USD' }: {
  balances: Balance[]
  /** What the last figure counts. */
  received: string
  /** Shown, at nothing, when there is nothing at all. */
  currency?: string
}) {
  const shown = balances.length ? balances : [{ currency, outstandingMinor: 0, overdueMinor: 0, receivedMinor: 0 }]
  return (
    <>
      {shown.map((b) => {
        const named = (label: string) => (shown.length > 1 ? `${tr(label)} (${b.currency})` : tr(label))
        return (
          <div key={b.currency} className="grid gap-4 sm:grid-cols-3">
            <StatCard label={named(msg('To pay'))} value={money(b.outstandingMinor, b.currency)} icon={HourglassIcon} colour="primary" />
            <StatCard label={named(msg('Overdue'))} value={money(b.overdueMinor, b.currency)} icon={AlertCircleIcon} colour="tertiary" />
            <StatCard label={named(received)} value={money(b.receivedMinor, b.currency)} icon={BanknoteIcon} colour="accent" />
          </div>
        )
      })}
    </>
  )
}
