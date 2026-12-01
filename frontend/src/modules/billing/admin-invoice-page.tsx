// One invoice, with everything an administrator can do to it.
import { useQuery } from '@tanstack/react-query'
import { BanIcon, BanknoteIcon, PencilIcon, SendIcon } from 'lucide-react'
import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'

import { useCan } from '@/auth/session'
import { useRunAction } from '@/components/app/actions'
import { RowMenu } from '@/components/app/list-page'
import { PageHeader, Problem } from '@/components/app/page'
import { Button, buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Download } from '@/components/app/download'
import { messageOf } from '@/lib/format'
import { money } from '@/lib/money'
import { msg, tr } from '@/lib/i18n'

import { invoicePath } from './admin-pages'
import { type InvoiceDetail, billingAdminApi } from './api'
import { InvoiceView } from './invoice-view'
import { InvoiceStanding, billingKey, useBillingChanged } from './model'
import { RecordDialog, usePaymentActions } from './payment-actions'
import { billingMay } from './permissions'

export const useInvoice = (invoiceId: string) =>
  useQuery({ queryKey: [billingKey, 'invoice', invoiceId], queryFn: () => billingAdminApi.invoice(invoiceId) })

const back = { to: '/admin/billing/invoices', label: msg('Invoices') }

function Invoice({ invoice }: { invoice: InvoiceDetail }) {
  const can = useCan()
  const changed = useBillingChanged()
  const { run, busy } = useRunAction(billingKey)
  const payments = usePaymentActions()
  const [recording, setRecording] = useState(false)
  const draft = invoice.status === 'draft'
  const open = invoice.status !== 'cancelled'
  const mayChange = can(billingMay.updateInvoices)

  const change = (id: string, question: { title: string; description: string; action: string }, send: () => Promise<unknown>, done: string, destructive = false) =>
    void run(
      {
        id,
        label: question.action,
        destructive,
        confirm: () => question,
        run: async () => {
          try {
            await send()
          } finally {
            await changed()
          }
        },
        done: () => done,
      },
      [invoice],
    )

  return (
    <>
      <PageHeader
        title={invoice.number ? tr('Invoice {number}', { number: invoice.number }) : tr('Draft invoice')}
        description={<Link to={`/admin/billing/invoices?q=${encodeURIComponent(invoice.teamName)}`} className="hover:underline">{invoice.teamName}</Link>}
        back={back}
        actions={
          <>
            <InvoiceStanding invoice={invoice} />
            <Download url={billingAdminApi.documentUrl(invoice.id)} check={() => billingAdminApi.invoice(invoice.id)} />
            {draft && mayChange && (
              <Link to={invoicePath(invoice.id, '/edit')} className={buttonVariants({ variant: 'outline' })}>
                <PencilIcon />{tr('Edit')}</Link>
            )}
            {open && mayChange && (
              <Button
                variant="destructive"
                disabled={busy}
                onClick={() =>
                  change(
                    'cancel',
                    {
                      title: tr('Cancel this invoice?'),
                      description: draft ? tr('The draft is withdrawn.') : tr('The team is told. It stays in their history, with nothing to pay.'),
                      action: tr('Cancel invoice'),
                    },
                    () => billingAdminApi.cancelInvoice(invoice.id),
                    tr('The invoice is cancelled.'),
                    true,
                  )
                }
              >
                <BanIcon />{tr('Cancel invoice')}</Button>
            )}
            {draft && mayChange && (
              <Button
                disabled={busy}
                onClick={() =>
                  change(
                    'issue',
                    {
                      title: tr('Issue this invoice?'),
                      description: tr('{teamName} is asked for {amount}. It cannot be changed afterwards.', { teamName: invoice.teamName, amount: money(invoice.totalMinor, invoice.currency) }),
                      action: tr('Issue'),
                    },
                    () => billingAdminApi.issue(invoice.id),
                    tr('The invoice is issued.'),
                  )
                }
              >
                <SendIcon />{tr('Issue')}</Button>
            )}
          </>
        }
      />
      <InvoiceView
        invoice={invoice}
        creditNote={(noteId) => (
          <Download variant="ghost" label={tr('Download')} url={billingAdminApi.creditNoteUrl(noteId)} check={() => billingAdminApi.invoice(invoice.id)} />
        )}
        record={
          payments.mayRecord && open && invoice.outstandingMinor > invoice.pendingMinor ? (
            <Button size="sm" onClick={() => setRecording(true)}>
              <BanknoteIcon />{tr('Record payment')}</Button>
          ) : undefined
        }
        actions={
          open && payments.actions.length
            ? (p) => (
                <RowMenu
                  row={p}
                  name={tr(p.kind === 'refund' ? msg('the refund of {amount}') : msg('the payment of {amount}'), { amount: money(p.amountMinor, p.currency) })}
                  actions={payments.actions}
                  busy={busy}
                  onPick={(action) => void run(action, [p])}
                />
              )
            : undefined
        }
      />
      <RecordDialog invoice={invoice} open={recording} onOpenChange={setRecording} />
      {payments.dialogs}
    </>
  )
}

export default function AdminInvoicePage() {
  const { invoiceId = '' } = useParams()
  const { data, error, refetch } = useInvoice(invoiceId)
  if (!data) {
    return (
      <>
        <PageHeader title={tr('Invoice')} back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return <Invoice key={data.id} invoice={data} />
}
