// A team's billing: its plan and what it owes, its invoices and its payments. Looking only: administrators record.
import { useQuery } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'

import { type TeamDetail } from '@/api'
import { Download } from '@/components/app/download'
import { Part } from '@/components/app/details'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import {
  Balances, InvoiceStanding, PaymentStanding, amount, billingKey, date, intervalNames, invoiceColumns, invoiceFilter,
  discountOf, limitNames, limitsOf, paymentColumns, paymentFilters, priceOf,
} from './model'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { messageOf } from '@/lib/format'
import { money } from '@/lib/money'
import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'

import { billingApi } from './api'
import { Autopay } from './autopay'
import { BilledAs } from './billed-as'
import { InvoiceView } from './invoice-view'
import { PayButton, Returned } from './pay-online'
import { billingTeamMay } from './permissions'

export const teamBillingPath = (teamId: string, rest = '') => `/teams/${teamId}/billing${rest}`
export const useTeamBilling = (teamId: string, enabled = true) =>
  useQuery({ queryKey: [billingKey, 'team', teamId], queryFn: () => billingApi.summary(teamId), enabled })

const newest = { page: 1, pageSize: 5, sort: '-createdAt', search: '', filters: {} }

/** The day billing counts from, which is the same everywhere. */
const today = () => new Date().toISOString().slice(0, 10)

function Plan({ teamId }: { teamId: string }) {
  const { data, error, refetch } = useTeamBilling(teamId)
  const offered = useQuery({ queryKey: [billingKey, 'offered'], queryFn: billingApi.offered })
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data) return <Skeleton className="h-64" />
  const plan = data.subscription
  const others = offered.data?.filter((p) => p.id !== plan?.planId) ?? []
  return (
    <>
      {data.balances && <Balances balances={data.balances} received={tr('Paid this year')} currency={plan?.currency} />}
      {data.credit && data.credit.length > 0 && (
        <p className="rounded-xl border bg-card p-4">
          {tr('Credit to use on later invoices: {amounts}', { amounts: data.credit.map((c) => money(c.amountMinor, c.currency)).join(' · ') })}
        </p>
      )}
      <Card>
        <CardContent className="grid gap-6">
          <SettingsPanel title={tr('Plan')} note={tr('An administrator changes your plan. Ask them if you need another.')}>
            <SettingRow
              title={tr('Current plan')}
              description={plan ? tr('Since {value}.', { value: date(plan.startedOn) }) : tr('This team is not on a plan.')}
              value={plan ? `${plan.planName} · ${priceOf(plan)}` : tr('None')}
            />
            {plan?.trialEndsOn && plan.trialEndsOn > today() && (
              <SettingRow
                title={tr('Free trial')}
                description={tr('The first invoice comes when it ends.')}
                value={tr('Until {day}', { day: date(plan.trialEndsOn) })}
              />
            )}
            {plan?.couponCode && plan.discountLeft !== 0 && (
              <SettingRow
                title={tr('Discount')}
                description={plan.discountLeft === null ? tr('On every invoice of this plan.') : tr('On {n} more invoices.', { n: plan.discountLeft })}
                value={`${plan.couponCode} · ${discountOf({ percentBps: plan.discountBps, amountMinor: plan.discountMinor, currency: plan.currency })}`}
              />
            )}
            {plan && (
              <SettingRow
                title={tr('Billing period')}
                description={plan.periodEnd ? tr('Billed again on {value}.', { value: date(plan.periodEnd) }) : tr('Paid once: it is not billed again.')}
                value={plan.interval === 'once' ? tr(intervalNames.once) : tr('From {day}', { day: date(plan.periodStart) })}
              />
            )}
            <SettingRow title={tr('Payment method')} description={tr('Pay an invoice online from its page, where that is offered, or in cash to an administrator.')} />
          </SettingsPanel>
          <SettingsPanel title={tr('What your plan allows')}>
            {data.usage.map((u) => (
              <SettingRow
                key={u.what}
                title={tr(limitNames[u.what] ?? u.what)}
                description={u.limit === null ? tr('No limit.') : u.used >= u.limit ? tr('No room for more.') : tr('Room for {n} more.', { n: u.limit - u.used })}
                tag={u.limit !== null && u.used >= u.limit ? <Status tone="warn">{tr('Full')}</Status> : undefined}
                value={u.limit === null ? String(u.used) : tr('{used} of {limit}', { used: u.used, limit: u.limit })}
              />
            ))}
          </SettingsPanel>
          {others.length > 0 && (
            <SettingsPanel title={tr('Other plans')}>
              {others.map((p) => (
                <SettingRow key={p.id} title={p.name} description={[p.description, ...p.features, limitsOf(p.limits)].filter(Boolean).join(' · ')} value={priceOf(p)} />
              ))}
            </SettingsPanel>
          )}
        </CardContent>
      </Card>
    </>
  )
}

/** The newest few of a list, with the way to all of it. */
export function Recent({ title, viewAll, query, empty, head, row, spare }: {
  title: string
  viewAll: string
  query: { data?: { items: { id: string }[] }; error: unknown; refetch: () => unknown }
  empty: string
  head: string[]
  row: (item: never) => ReactNode[]
  /** The column left out where the screen is narrow, so that the amounts stay in view. */
  spare: number
}) {
  const { data, error, refetch } = query
  const narrow = (i: number) => (i === spare ? 'hidden sm:table-cell' : undefined)
  return (
    <Card className="min-w-0">
      <CardContent>
        <Part title={title} viewAll={data && data.items.length > 0 ? viewAll : undefined}>
          {error ? (
            <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
          ) : !data ? (
            <Skeleton className="h-32" />
          ) : data.items.length === 0 ? (
            <p className="text-muted-foreground">{empty}</p>
          ) : (
            <Table aria-label={title}>
              <TableHeader>
                <TableRow>{head.map((h, i) => <TableHead key={h} className={narrow(i)}>{tr(h)}</TableHead>)}</TableRow>
              </TableHeader>
              <TableBody>
                {data.items.map((item) => (
                  <TableRow key={item.id}>
                    {row(item as never).map((cell, i) => <TableCell key={head[i]} className={cn('whitespace-nowrap', narrow(i))}>{cell}</TableCell>)}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Part>
      </CardContent>
    </Card>
  )
}

function RecentInvoices({ teamId }: { teamId: string }) {
  const query = useQuery({ queryKey: [billingKey, 'team', teamId, 'invoices'], queryFn: () => billingApi.invoices(teamId, newest) })
  return (
    <Recent
      title={tr('Latest invoices')}
      viewAll={teamBillingPath(teamId, '/invoices')}
      query={query}
      empty={tr('No invoices yet.')}
      head={[msg('Number'), msg('Status'), msg('Total'), msg('Due')]}
      spare={3}
      row={(i: Awaited<ReturnType<typeof billingApi.invoices>>['items'][number]) => [
        <Link to={teamBillingPath(teamId, `/invoices/${i.id}`)} className="font-medium text-primary-strong hover:underline">{i.number}</Link>,
        <InvoiceStanding invoice={i} />,
        amount(i.totalMinor, i.currency),
        date(i.dueOn),
      ]}
    />
  )
}

function RecentPayments({ teamId }: { teamId: string }) {
  const query = useQuery({ queryKey: [billingKey, 'team', teamId, 'payments'], queryFn: () => billingApi.payments(teamId, newest) })
  return (
    <Recent
      title={tr('Latest payments')}
      viewAll={teamBillingPath(teamId, '/payments')}
      query={query}
      empty={tr('No payments yet.')}
      head={[msg('Date'), msg('Invoice'), msg('Status'), msg('Amount')]}
      spare={1}
      row={(p: Awaited<ReturnType<typeof billingApi.payments>>['items'][number]) => [
        date(p.paidOn),
        p.invoiceNumber,
        <PaymentStanding payment={p} />,
        amount(p.kind === 'refund' ? -p.amountMinor : p.amountMinor, p.currency),
      ]}
    />
  )
}

function Overview({ team }: { team: TeamDetail }) {
  const may = (permission: string) => team.permissions.includes(permission)
  return (
    <>
      <TeamNav team={team} current="billing" />
      <PageHeader title={tr('Billing')} description={tr('The plan, invoices and payments of {name}.', { name: team.name })} />
      {may(billingTeamMay.viewSubscription) && <Plan teamId={team.id} />}
      {may(billingTeamMay.viewSubscription) && (
        <div className="grid items-start gap-4 xl:grid-cols-2">
          <Autopay teamId={team.id} mayChange={may(billingTeamMay.changeBilling)} />
          <BilledAs teamId={team.id} mayChange={may(billingTeamMay.changeBilling)} />
        </div>
      )}
      <div className="grid items-start gap-4 xl:grid-cols-2">
        {may(billingTeamMay.viewInvoices) && <RecentInvoices teamId={team.id} />}
        {may(billingTeamMay.viewPayments) && <RecentPayments teamId={team.id} />}
      </div>
    </>
  )
}

export function TeamBillingPage() {
  return (
    <WithTeam needs={[billingTeamMay.viewSubscription, billingTeamMay.viewInvoices, billingTeamMay.viewPayments]}>
      {(team) => <Overview team={team} />}
    </WithTeam>
  )
}

function Invoices({ team }: { team: TeamDetail }) {
  const list = defineList({
    key: `billing-invoices:${team.id}`,
    fetch: (params) => billingApi.invoices(team.id, params),
    id: (i) => i.id,
    name: (i) => i.number ?? '',
    defaultSort: '-createdAt',
    search: tr('Search by number'),
    empty: tr('No invoices yet'),
    columns: invoiceColumns((i) => teamBillingPath(team.id, `/invoices/${i.id}`)),
    filters: [invoiceFilter(false)],
  })
  return <ListPage above={<TeamNav team={team} current="billing" />} title={tr('Invoices')} description={tr('What {name} has been billed.', { name: team.name })} list={list} />
}

export function TeamInvoicesPage() {
  return <WithTeam needs={billingTeamMay.viewInvoices}>{(team) => <Invoices team={team} />}</WithTeam>
}

function Payments({ team }: { team: TeamDetail }) {
  const list = defineList({
    key: `billing-payments:${team.id}`,
    fetch: (params) => billingApi.payments(team.id, params),
    id: (p) => p.id,
    name: (p) => p.invoiceNumber,
    defaultSort: '-createdAt',
    search: tr('Search by reference or invoice'),
    empty: tr('No payments yet'),
    columns: paymentColumns((p) => teamBillingPath(team.id, `/invoices/${p.invoiceId}`)),
    filters: paymentFilters,
  })
  return <ListPage above={<TeamNav team={team} current="billing" />} title={tr('Payments')} description={tr('What {name} has paid, and what was given back.', { name: team.name })} list={list} />
}

export function TeamPaymentsPage() {
  return <WithTeam needs={billingTeamMay.viewPayments}>{(team) => <Payments team={team} />}</WithTeam>
}

function Invoice({ team, invoiceId }: { team: TeamDetail; invoiceId: string }) {
  const { data, error, refetch } = useQuery({
    queryKey: [billingKey, 'team', team.id, 'invoice', invoiceId],
    queryFn: () => billingApi.invoice(team.id, invoiceId),
  })
  const back = { to: teamBillingPath(team.id, '/invoices'), label: tr('Invoices') }
  if (!data) {
    return (
      <>
        <PageHeader title={tr('Invoice')} back={back} />
        {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : <Skeleton className="h-96" />}
      </>
    )
  }
  return (
    <>
      <PageHeader
        title={tr('Invoice {number}', { number: data.number ?? '' })}
        description={team.name}
        back={back}
        actions={
          <>
            <InvoiceStanding invoice={data} />
            <Download url={billingApi.documentUrl(team.id, data.id)} check={() => billingApi.invoice(team.id, data.id)} />
            {data.payable && <PayButton teamId={team.id} invoiceId={data.id} />}
          </>
        }
      />
      <Returned team={team} />
      <InvoiceView
        invoice={data}
        creditNote={(noteId) => (
          <Download variant="ghost" label={tr('Download')} url={billingApi.creditNoteUrl(team.id, noteId)} check={() => billingApi.invoice(team.id, data.id)} />
        )}
      />
    </>
  )
}

export function TeamInvoicePage() {
  const { invoiceId = '' } = useParams()
  return <WithTeam needs={billingTeamMay.viewInvoices}>{(team) => <Invoice team={team} invoiceId={invoiceId} />}</WithTeam>
}
