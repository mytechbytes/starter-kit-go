// An invoice on screen: both parties and its days at the side; its lines, sums and records of money in the middle.
import { BuildingIcon, CalendarClockIcon, CalendarIcon, HashIcon, MailIcon, MapPinIcon, ReceiptTextIcon, UserIcon } from 'lucide-react'
import { Fragment, type ReactNode } from 'react'

import { Facts, Part } from '@/components/app/details'
import { Card, CardContent } from '@/components/ui/card'
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { money, percentOf } from '@/lib/money'
import { tr } from '@/lib/i18n'

import { InvoiceDetail, Payment } from './api'
import { PaymentStanding, amount, date, kindOf } from './model'

/** A column left out where the screen is narrow, so that the amounts stay in view. */
const wide = 'hidden sm:table-cell'

function Lines({ invoice }: { invoice: InvoiceDetail }) {
  // The label stands under the unit price; where that column is left out, under the description.
  const sum = (label: string, minor: number, strong = false) => (
    <TableRow className={strong ? 'font-semibold' : 'font-normal'}>
      <TableCell colSpan={2} className={wide} />
      <TableCell className="text-right">{label}</TableCell>
      <TableCell className="text-right">{amount(minor, invoice.currency)}</TableCell>
    </TableRow>
  )
  return (
    <Table aria-label={tr('Lines')}>
      <TableHeader>
        <TableRow>
          <TableHead>{tr('Description')}</TableHead>
          <TableHead className={`${wide} text-right`}>{tr('Quantity')}</TableHead>
          <TableHead className={`${wide} text-right`}>{tr('Unit price')}</TableHead>
          <TableHead className="text-right">{tr('Amount')}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {invoice.items.map((item, index) => (
          <TableRow key={index}>
            <TableCell className="whitespace-normal break-words sm:min-w-40">
              {item.description}
              <p className="mt-1 text-muted-foreground sm:hidden">{item.quantity} × {money(item.unitAmountMinor, invoice.currency)}</p>
            </TableCell>
            <TableCell className={`${wide} text-right tabular-nums`}>{item.quantity}</TableCell>
            <TableCell className={`${wide} text-right`}>{amount(item.unitAmountMinor, invoice.currency)}</TableCell>
            <TableCell className="text-right">{amount(item.amountMinor, invoice.currency)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
      <TableFooter className="bg-transparent">
        {sum(tr('Subtotal'), invoice.subtotalMinor)}
        {invoice.discountMinor > 0 && sum(`${tr('Discount')} (${tr(invoice.discountLabel)})`, -invoice.discountMinor)}
        {invoice.taxLines.length > 0
          ? invoice.taxLines.map((line) => <Fragment key={line.label}>{sum(`${line.label} ${percentOf(line.rateBps)}%`, line.minor)}</Fragment>)
          : invoice.taxMinor > 0 && sum(`${invoice.taxLabel || tr('Tax')} ${percentOf(invoice.taxRateBps)}%`, invoice.taxMinor)}
        {sum(tr('Total'), invoice.totalMinor, true)}
        {invoice.paidMinor > 0 && sum(tr('Received'), invoice.paidMinor)}
        {invoice.creditedMinor > 0 && sum(tr('Credit'), invoice.creditedMinor)}
        {invoice.refundedMinor > 0 && sum(tr('Given back'), invoice.refundedMinor)}
        {invoice.pendingMinor > 0 && sum(tr('Awaited'), invoice.pendingMinor)}
        {invoice.number && invoice.status !== 'cancelled' && sum(tr('To pay'), invoice.outstandingMinor, true)}
      </TableFooter>
    </Table>
  )
}

function Records({ payments, actions }: { payments: Payment[]; actions?: (payment: Payment) => ReactNode }) {
  if (payments.length === 0) return <p className="text-muted-foreground">{tr('No money has been recorded.')}</p>
  return (
    <Table aria-label={tr('Payments')}>
      <TableHeader>
        <TableRow>
          <TableHead>{tr('Date')}</TableHead>
          <TableHead className={wide}>{tr('Kind')}</TableHead>
          <TableHead>{tr('Status')}</TableHead>
          <TableHead className={wide}>{tr('Reference')}</TableHead>
          <TableHead className="text-right">{tr('Amount')}</TableHead>
          {actions && <TableHead className="w-16 text-right">{tr('Actions')}</TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {payments.map((p) => (
          <TableRow key={p.id}>
            <TableCell className="whitespace-nowrap">{date(p.paidOn)}</TableCell>
            <TableCell className={wide}>{kindOf(p)}</TableCell>
            <TableCell className="whitespace-normal sm:min-w-40">
              <PaymentStanding payment={p} />
              {p.reference && <p className="mt-1 break-all text-muted-foreground sm:hidden">{tr('Ref. {reference}', { reference: p.reference })}</p>}
              {/* What administrators wrote; a team is not sent it. */}
              {[p.notes, p.cancelReason && tr('Cancelled: {reason}', { reason: p.cancelReason }), p.recordedBy && tr('Recorded by {name}', { name: p.recordedBy })]
                .filter(Boolean)
                .map((text) => <p key={text as string} className="mt-1 break-words text-muted-foreground">{text}</p>)}
            </TableCell>
            <TableCell className={`${wide} break-all whitespace-normal`}>{p.reference || '—'}</TableCell>
            <TableCell className="text-right">{amount(p.kind === 'refund' ? -p.amountMinor : p.amountMinor, p.currency)}</TableCell>
            {actions && <TableCell className="text-right">{actions(p)}</TableCell>}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** What was taken back from this invoice, and what credit from others it used. */
function Credit({ invoice, download }: { invoice: InvoiceDetail; download: (noteId: string) => ReactNode }) {
  if (invoice.creditNotes.length === 0 && invoice.appliedCredit.length === 0) return null
  return (
    <Part title={tr('Credit')}>
      <ul className="grid gap-3">
        {invoice.creditNotes.map((note) => (
          <li key={note.id} className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <span className="grid min-w-0 flex-1 basis-60 gap-0.5">
              <span className="font-medium">{tr('Credit note {number}', { number: note.number })}</span>
              <span className="break-words text-muted-foreground">{note.reason}</span>
              <span className="text-muted-foreground">
                {[
                  note.forgivenMinor > 0 && tr('{amount} no longer owed', { amount: money(note.forgivenMinor, note.currency) }),
                  note.balanceMinor > 0 && tr('{amount} kept as credit', { amount: money(note.balanceMinor, note.currency) }),
                ].filter(Boolean).join(' · ')}
              </span>
            </span>
            <span>{amount(note.totalMinor, note.currency)}</span>
            {download(note.id)}
          </li>
        ))}
        {invoice.appliedCredit.map((used) => (
          <li key={used.creditNoteNumber} className="flex flex-wrap items-center justify-between gap-4">
            <span>{tr('Used from credit note {number}', { number: used.creditNoteNumber })}</span>
            <span>{amount(used.amountMinor, invoice.currency)}</span>
          </li>
        ))}
      </ul>
    </Part>
  )
}

export function InvoiceView({ invoice, record, actions, creditNote }: {
  invoice: InvoiceDetail
  /** The button that downloads a credit note. */
  creditNote: (noteId: string) => ReactNode
  /** The button for recording money, beside the payments. */
  record?: ReactNode
  /** What can be done to a record of money. */
  actions?: (payment: Payment) => ReactNode
}) {
  const { billedTo, billedFrom } = invoice
  // A draft has no parties yet: they are fixed when it is issued.
  const to = billedTo.name || invoice.teamName
  return (
    <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,2.5fr)]">
      <Card>
        <CardContent className="grid gap-5">
          <Facts
            title={tr('Invoice')}
            facts={[
              { icon: HashIcon, label: tr('Number'), value: invoice.number ?? tr('Given when issued') },
              { icon: CalendarIcon, label: tr('Issued'), value: date(invoice.issuedAt?.slice(0, 10)) },
              { icon: CalendarClockIcon, label: tr('Due'), value: date(invoice.dueOn) },
              ...(invoice.placeOfSupply ? [{ icon: MapPinIcon, label: tr('Place of supply'), value: invoice.placeOfSupply }] : []),
              ...(invoice.taxCode ? [{ icon: HashIcon, label: tr('SAC code'), value: invoice.taxCode }] : []),
            ]}
          />
          <Facts
            title={tr('Billed to')}
            facts={[
              { icon: BuildingIcon, label: tr('Team'), value: to },
              { icon: UserIcon, label: tr('Contact'), value: billedTo.contact },
              { icon: MailIcon, label: tr('Email'), value: billedTo.email },
              ...(billedTo.address ? [{ icon: MapPinIcon, label: tr('Address'), value: <span className="whitespace-pre-line">{billedTo.address}</span> }] : []),
              ...(billedTo.taxId ? [{ icon: ReceiptTextIcon, label: tr('Tax ID'), value: billedTo.taxId }] : []),
            ]}
          />
          {billedFrom.name && (
            <Facts
              title={tr('From')}
              facts={[
                { icon: BuildingIcon, label: tr('Seller'), value: billedFrom.name },
                { icon: MapPinIcon, label: tr('Address'), value: billedFrom.address && <span className="whitespace-pre-line">{billedFrom.address}</span> },
                { icon: ReceiptTextIcon, label: tr('Tax ID'), value: billedFrom.taxId },
              ]}
            />
          )}
        </CardContent>
      </Card>
      <Card className="min-w-0">
        <CardContent className="grid gap-6">
          <Lines invoice={invoice} />
          <Credit invoice={invoice} download={creditNote} />
          {invoice.taxNote && (
            <Part title={tr('Tax')}>
              <p className="break-words whitespace-pre-line">{invoice.taxNote}</p>
            </Part>
          )}
          {invoice.notes && (
            <Part title={tr('Notes')}>
              <p className="break-words whitespace-pre-line">{invoice.notes}</p>
            </Part>
          )}
          {invoice.payments && invoice.number && (
            <Part title={tr('Payments')} action={record}>
              <Records payments={invoice.payments} actions={actions} />
            </Part>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
