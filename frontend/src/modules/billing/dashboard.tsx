// The money taken, on the platform's dashboard.
import { BanknoteIcon } from 'lucide-react'
import { useState } from 'react'

import { useCan } from '@/auth/session'
import { SelectOne } from '@/components/app/select-one'
import { DonutChart } from '@/components/dashboard/charts'
import { Panel } from '@/components/dashboard/panel'
import { StatCard } from '@/components/dashboard/stat-card'
import { msg, tr } from '@/lib/i18n'
import { decimalsOf, money } from '@/lib/money'

import { billingMay } from './permissions'
import { type DashboardMoney, dashboardMoney } from './schema'

/** What the dashboard's answer says of money; nothing for someone who may not see it. */
const taken = (data: unknown) => dashboardMoney.safeParse((data as { payments?: unknown } | undefined)?.payments).data

export function MoneyFigures({ data }: { data?: unknown }) {
  const payments = taken(data)
  return payments?.map((p) => (
    <StatCard
      key={p.currency}
      label={payments.length > 1 ? tr('Total payments ({currency})', { currency: p.currency }) : tr('Total payments')}
      value={money(p.receivedMinor, p.currency)}
      icon={BanknoteIcon}
      colour="accent"
    />
  ))
}

export function MoneyChart({ data }: { data?: unknown }) {
  const payments = taken(data)
  return payments && <Payments payments={payments} />
}

/** One currency at a time: amounts of different currencies are never added together. */
function Payments({ payments }: { payments: DashboardMoney }) {
  const [chosen, setChosen] = useState('')
  const shown = payments.find((p) => p.currency === chosen) ?? payments[0]
  const amounts = shown
    ? ([[msg('Received'), shown.receivedMinor], [msg('Awaited'), shown.awaitedMinor], [msg('Given back'), shown.refundedMinor]] as const)
    : []
  // The chart draws sizes; the words beside it are written from whole amounts.
  const size = (minor: number) => minor / 10 ** decimalsOf(shown.currency)
  return (
    <Panel
      title={tr('Payments')}
      icon={BanknoteIcon}
      viewAll={useCan()(billingMay.viewPayments) ? '/admin/billing/payments' : undefined}
      table={shown && { head: [tr('Status'), tr('Amount')], rows: amounts.map(([name, minor]) => [tr(name), money(minor, shown.currency)]) }}
    >
      {!shown ? (
        <p className="text-muted-foreground">{tr('No payments yet.')}</p>
      ) : (
        <>
          {payments.length > 1 && (
            <div className="justify-self-start">
              <SelectOne label={tr('Currency')} size="sm" value={shown.currency} options={payments.map((p) => ({ value: p.currency, label: p.currency }))} onChange={setChosen} />
            </div>
          )}
          <DonutChart
            parts={amounts.map(([name, minor]) => ({ name: tr(name), value: size(minor) }))}
            total={money(shown.receivedMinor, shown.currency)}
            totalLabel={tr('Received')}
          />
        </>
      )}
    </Panel>
  )
}
