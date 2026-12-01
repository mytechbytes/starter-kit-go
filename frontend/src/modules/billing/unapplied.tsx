// Money received online that is on no invoice, waiting for an administrator to give it back.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { useCan } from '@/auth/session'
import { confirm } from '@/components/app/confirm'
import { Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { messageOf, onDay } from '@/lib/format'
import { money } from '@/lib/money'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

import { type UnappliedMoney, billingAdminApi } from './api'
import { billingKey, providerName, useBillingChanged } from './model'
import { billingMay } from './permissions'

/** Why the server says money is on no invoice, in a sentence. */
const reasons: Record<string, string> = {
  'the invoice was cancelled': msg('The invoice was cancelled.'),
  'it is in another currency than the invoice': msg('It is in another currency than the invoice.'),
  'less than this was owed on the invoice': msg('Less than this was owed on the invoice.'),
  'this page was paid twice': msg('The same payment page was paid twice.'),
  'the provider could not give it back': msg('The payment provider could not give it back.'),
}

/** Nothing is shown while there is none. */
export function Unapplied() {
  const can = useCan()
  const changed = useBillingChanged()
  const { data, error, refetch } = useQuery({ queryKey: [billingKey, 'unapplied'], queryFn: billingAdminApi.unapplied })
  if (error) return <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
  if (!data?.length) return null

  const giveBack = async (held: UnappliedMoney) => {
    const said = { amount: money(held.amountMinor, held.currency), team: held.teamName }
    const sure = await confirm({
      title: tr('Give {amount} back?', said),
      description: tr('The payment provider is asked to return it to whoever paid for {team}. This cannot be undone.', said),
      action: tr('Give back'),
      destructive: true,
    })
    if (!sure) return
    try {
      await billingAdminApi.giveBack(held.id)
      toast.success(tr('The money is being given back.'))
    } catch (failed) {
      toast.error(messageOf(failed))
    }
    await changed()
  }

  return (
    <Card>
      <CardContent>
        <SettingsPanel title={tr('Money on no invoice')} note={tr('Received online, and not counted on the invoice it was meant for.')}>
          {data.map((item) => (
            <SettingRow
              key={item.id}
              title={`${item.teamName} · ${item.invoiceNumber}`}
              tag={item.status === 'returning' ? <Status tone="info">{tr('On its way back')}</Status> : <Status tone="warn">{tr('Waiting')}</Status>}
              description={
                <span className="grid gap-1">
                  {item.note && <span>{tr(reasons[item.note] ?? item.note)}</span>}
                  <span className="break-all">{tr('{provider} payment {id}, {day}.', { provider: providerName(item.provider), id: item.providerPaymentId, day: onDay(item.receivedAt) })}</span>
                  <Link to={`/admin/billing/invoices/${item.invoiceId}`} className="justify-self-start font-medium text-primary-strong hover:underline">{tr('See the invoice')}</Link>
                </span>
              }
              value={money(item.amountMinor, item.currency)}
            >
              {item.status === 'unapplied' && can(billingMay.updatePayments) && (
                <Button variant="outline" aria-label={tr('Give back {amount} to {team}', { amount: money(item.amountMinor, item.currency), team: item.teamName })} onClick={() => void giveBack(item)}>
                  {tr('Give back')}</Button>
              )}
            </SettingRow>
          ))}
        </SettingsPanel>
      </CardContent>
    </Card>
  )
}
