// Settings → Billing: the current team's plan and latest invoices, with the way to the rest.
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

import { type SessionTeam } from '@/api'
import { useSession } from '@/auth/session'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { buttonVariants } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Download } from '@/components/app/download'
import { rowButton } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { money } from '@/lib/money'
import { cn } from '@/lib/utils'
import { tr } from '@/lib/i18n'

import { billingApi } from './api'
import { billingKey, date, priceOf } from './model'
import { billingTeamMay } from './permissions'
import { teamBillingPath, useTeamBilling } from './team-pages'

const lastThree = { page: 1, pageSize: 3, sort: '-createdAt', search: '', filters: {} }

function OfTeam({ team, permissions }: { team: SessionTeam; permissions: string[] }) {
  const may = (permission: string) => permissions.includes(permission)
  const summary = useTeamBilling(team.id, may(billingTeamMay.viewSubscription))
  const invoices = useQuery({
    queryKey: [billingKey, 'team', team.id, 'recent'],
    queryFn: () => billingApi.invoices(team.id, lastThree),
    enabled: may(billingTeamMay.viewInvoices),
  })
  const error = summary.error ?? invoices.error
  if (error) return <Problem retry={() => { void summary.refetch(); void invoices.refetch() }}>{messageOf(error)}</Problem>
  if (summary.isLoading || invoices.isLoading) return <Skeleton className="h-64" />
  const plan = summary.data?.subscription
  return (
    <>
      {summary.data && (
        <SettingRow
          title={tr('Plan')}
          description={!plan ? tr('This team is not on a plan.') : plan.periodEnd ? tr('Billed again on {value}.', { value: date(plan.periodEnd) }) : tr('Paid once.')}
          value={plan ? `${plan.planName} · ${priceOf(plan)}` : tr('None')}
        />
      )}
      <SettingRow title={tr('Payment method')} description={tr('Payments are made in cash and recorded by an administrator.')} value={tr('Cash')} />
      {invoices.data?.items.map((invoice) => (
        <SettingRow
          key={invoice.id}
          title={tr('Invoice {number}', { number: invoice.number ?? '' })}
          description={invoice.status === 'cancelled' ? tr('Cancelled') : invoice.outstandingMinor === 0 ? tr('Nothing to pay') : tr('{amount} to pay by {value}', { amount: money(invoice.outstandingMinor, invoice.currency), value: date(invoice.dueOn) })}
          value={money(invoice.totalMinor, invoice.currency)}
        >
          <Download
            variant="ghost"
            label={tr('Download')}
            name={tr('Download invoice {number}', { number: invoice.number ?? '' })}
            url={billingApi.documentUrl(team.id, invoice.id)}
            check={() => billingApi.invoice(team.id, invoice.id)}
          />
        </SettingRow>
      ))}
      <SettingRow title={tr('All billing')} description={tr('Every invoice and payment of this team.')}>
        <Link to={teamBillingPath(team.id)} className={cn(buttonVariants({ variant: 'outline' }), rowButton)}>{tr('Open billing')}</Link>
      </SettingRow>
    </>
  )
}

export function BillingSection() {
  const { teams, activeTeamId, teamPermissions } = useSession()
  const team = teams.find((t) => t.id === activeTeamId)
  const may = [billingTeamMay.viewSubscription, billingTeamMay.viewInvoices, billingTeamMay.viewPayments].some((p) => teamPermissions.includes(p))
  return (
    <SettingsPanel title={tr('Billing')} note={team ? tr('The plan and invoices of {name}, your current team.', { name: team.name }) : tr('Plans and invoices belong to teams.')}>
      {!team ? (
        <p className="py-5 text-muted-foreground">{tr('You are not in a team.')}</p>
      ) : !may ? (
        <p className="py-5 text-muted-foreground">{tr('Your role in this team does not include billing. Its owner or an admin can see it.')}</p>
      ) : (
        <OfTeam key={team.id} team={team} permissions={teamPermissions} />
      )}
    </SettingsPanel>
  )
}
