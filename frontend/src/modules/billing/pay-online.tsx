// Paying an invoice online: the way to the provider's page, and what became of it once the payer is back.
import { useQuery } from '@tanstack/react-query'
import { CreditCardIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { type TeamDetail } from '@/api'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { leaving } from '@/features/security/connection-rows'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr } from '@/lib/i18n'

import { type CheckoutStatus, billingApi } from './api'
import { useBillingChanged } from './model'
import { billingTeamMay } from './permissions'

export function PayButton({ teamId, invoiceId }: { teamId: string; invoiceId: string }) {
  const [busy, setBusy] = useState(false)
  return (
    <Button
      disabled={busy}
      onClick={async () => {
        setBusy(true)
        try {
          // The button stays busy while the browser leaves.
          leaving.to((await billingApi.pay(teamId, invoiceId)).url)
        } catch (error) {
          toast.error(messageOf(error))
          setBusy(false)
        }
      }}
    >
      {busy ? <Spinner /> : <CreditCardIcon />}
      {tr('Pay online')}
    </Button>
  )
}

const said: Record<CheckoutStatus, string> = {
  creating: msg('Waiting to hear from the payment provider.'),
  open: msg('Waiting to hear from the payment provider.'),
  paid: msg('Thank you. Your payment is received.'),
  expired: msg('The payment was not completed. You can try again.'),
  cancelled: msg('The payment was not completed. You can try again.'),
  failed: msg('The payment was not completed. You can try again.'),
  unapplied: msg('Your payment arrived, but this invoice could not take it. An administrator will return it or tell you what happens.'),
  returning: msg('Your payment could not be used and is on its way back to you.'),
  returned: msg('Your payment could not be used and has been returned to you.'),
}

/** How often, and how many times, the provider is asked while someone who came back waits. */
export const asking = { every: 4000, times: 8 }

function Outcome({ teamId, checkoutId, onDone }: { teamId: string; checkoutId: string; onDone: () => void }) {
  const changed = useBillingChanged()
  // The server asks the provider: nothing the browser brought back is believed.
  const { data, error, refetch, isFetching } = useQuery({
    // Not under billing's name, so that reading billing again does not ask the provider again.
    queryKey: ['checkout', teamId, checkoutId],
    queryFn: () => billingApi.check(teamId, checkoutId),
    gcTime: 0,
    refetchInterval: (q) => {
      const status = q.state.data?.status
      return (status === 'open' || status === 'creating') && q.state.dataUpdateCount < asking.times ? asking.every : false
    },
  })
  const status = data?.status
  const waiting = status === 'open' || status === 'creating'
  useEffect(() => {
    if (status && !waiting) void changed()
  }, [status]) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div
      role="status"
      className={`flex flex-wrap items-center gap-3 rounded-lg p-3 text-sm ${
        status === 'paid' ? 'bg-success-soft text-success-strong' : waiting || !status ? 'bg-primary-soft text-primary-strong' : 'bg-warning-soft text-warning-strong'
      }`}
    >
      {isFetching && <Spinner />}
      <span className="flex-1 basis-64">{error ? messageOf(error) : status ? tr(said[status]) : tr('Waiting to hear from the payment provider.')}</span>
      {(error || waiting) && <Button variant="outline" size="sm" disabled={isFetching} onClick={() => void refetch()}>{tr('Check again')}</Button>}
      {!waiting && status && <Button variant="outline" size="sm" onClick={onDone}>{tr('Close')}</Button>}
    </div>
  )
}

/** Shown on an invoice's page to someone back from paying it. */
export function Returned({ team }: { team: TeamDetail }) {
  const [address, setAddress] = useSearchParams()
  const checkoutId = address.get('checkout')
  if (!checkoutId || !team.permissions.includes(billingTeamMay.payInvoices)) return null
  return (
    <Outcome
      teamId={team.id}
      checkoutId={checkoutId}
      // The provider adds more of its own to the address: all of it goes.
      onDone={() => setAddress({}, { replace: true })}
    />
  )
}
