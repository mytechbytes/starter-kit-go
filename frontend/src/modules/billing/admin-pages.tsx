// Billing as administrators run it: where money stands, every invoice and every record of money.
import { useQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'

import { useCan } from '@/auth/session'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { PageHeader, Problem } from '@/components/app/page'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Balances, InvoiceStanding, PaymentStanding, amount, billingKey, date, invoiceColumns, invoiceFilter, paymentColumns, paymentFilters,
} from './model'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'

import { type Invoice, type Payment, billingAdminApi } from './api'
import { usePaymentActions } from './payment-actions'
import { billingMay } from './permissions'
import { Recent } from './team-pages'
import { Unapplied } from './unapplied'

export const invoicePath = (invoiceId: string, rest = '') => `/admin/billing/invoices/${invoiceId}${rest}`

const newest = { page: 1, pageSize: 5, sort: '-createdAt', search: '', filters: {} }
const link = 'font-medium text-primary-strong hover:underline'

export function BillingOverviewPage() {
  const can = useCan()
  const summary = useQuery({ queryKey: [billingKey, 'summary'], queryFn: billingAdminApi.summary })
  const invoices = useQuery({ queryKey: [billingKey, 'newest', 'invoices'], queryFn: () => billingAdminApi.invoices(newest) })
  const payments = useQuery({
    queryKey: [billingKey, 'newest', 'payments'],
    queryFn: () => billingAdminApi.payments(newest),
    enabled: can(billingMay.viewPayments),
  })
  return (
    <>
      <PageHeader
        title={tr('Billing')}
        description={tr('What teams owe and have paid.')}
        actions={
          can(billingMay.createInvoices) && (
            <Link to="/admin/billing/invoices/new" className={buttonVariants()}>
              <PlusIcon />{tr('New invoice')}</Link>
          )
        }
      />
      {summary.error ? (
        <Problem retry={() => void summary.refetch()}>{messageOf(summary.error)}</Problem>
      ) : !summary.data ? (
        <Skeleton className="h-24" />
      ) : (
        <Balances balances={summary.data} received={tr('Received, last 30 days')} />
      )}
      {can(billingMay.viewPayments) && <Unapplied />}
      <div className="grid items-start gap-4 xl:grid-cols-2">
        <Recent
          title={tr('Latest invoices')}
          viewAll="/admin/billing/invoices"
          query={invoices}
          empty={tr('No invoices yet.')}
          head={['Number', 'Team', 'Status', 'Total']}
          spare={1}
          row={(i: Invoice) => [
            <Link to={invoicePath(i.id)} className={link}>{i.number ?? tr('Draft')}</Link>,
            i.teamName,
            <InvoiceStanding invoice={i} />,
            amount(i.totalMinor, i.currency),
          ]}
        />
        {can(billingMay.viewPayments) && (
          <Recent
            title={tr('Latest payments')}
            viewAll="/admin/billing/payments"
            query={payments}
            empty={tr('No payments yet.')}
            head={['Date', 'Team', 'Status', 'Amount']}
            spare={1}
            row={(p: Payment) => [
              <Link to={invoicePath(p.invoiceId)} className={link}>{date(p.paidOn)}</Link>,
              p.teamName,
              <PaymentStanding payment={p} />,
              amount(p.kind === 'refund' ? -p.amountMinor : p.amountMinor, p.currency),
            ]}
          />
        )}
      </div>
    </>
  )
}

export function InvoicesPage() {
  const can = useCan()
  const navigate = useNavigate()
  const list = defineList({
    key: 'billing-invoices:all',
    fetch: billingAdminApi.invoices,
    id: (i) => i.id,
    name: (i) => i.number ?? tr('the draft for {name}', { name: i.teamName }),
    defaultSort: '-createdAt',
    search: tr('Search by number or team'),
    empty: tr('No invoices yet'),
    columns: invoiceColumns((i) => invoicePath(i.id), true),
    filters: [invoiceFilter(true)],
  })
  return (
    <ListPage
      title={tr('Invoices')}
      description={tr("Every team's invoices, drafts included.")}
      list={list}
      create={can(billingMay.createInvoices) ? { label: tr('New invoice'), onClick: () => navigate('/admin/billing/invoices/new') } : undefined}
    />
  )
}

export function PaymentsPage() {
  const { actions, dialogs } = usePaymentActions()
  const list = defineList<Payment>({
    key: 'billing-payments:all',
    fetch: billingAdminApi.payments,
    id: (p) => p.id,
    name: (p) => tr('the {kind} of {invoiceNumber}', { kind: p.kind, invoiceNumber: p.invoiceNumber }),
    defaultSort: '-createdAt',
    search: tr('Search by reference, invoice or team'),
    empty: tr('No payments yet'),
    columns: paymentColumns((p) => invoicePath(p.invoiceId), true),
    filters: paymentFilters,
    actions: actions.length ? actions : undefined,
  })
  return (
    <ListPage title={tr('Payments')} description={tr('Cash received and given back. To record a payment, open its invoice.')} list={list}>
      {dialogs}
    </ListPage>
  )
}
