// Which team is on which plan, and putting teams on them.
import { ArrowLeftRightIcon, BanIcon } from 'lucide-react'
import { useState } from 'react'

import { useCan } from '@/auth/session'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { CheckboxField, FormDialog, SelectField, TextField } from '@/components/app/form'
import { Status } from '@/components/app/page'
import { useSayWhenItFails } from '@/features/teams/model'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Subscription, billingAdminApi } from './api'
import { date, discountOf, priceOf, useBillingChanged } from './model'
import { billingMay } from './permissions'
import { usePlans } from './plans-page'
import { TeamField } from './team-field'

const columns = [
  { id: 'team', label: msg('Team'), sortable: true, always: true, cell: (s: Subscription) => <span className="font-medium">{s.teamName}</span> },
  { id: 'plan', label: msg('Plan'), cell: (s: Subscription) => s.planName },
  {
    id: 'price',
    label: msg('Price'),
    cell: (s: Subscription) => (
      <span className="grid gap-0.5">
        {priceOf(s)}
        {s.couponCode && s.discountLeft !== 0 && (
          <span className="text-xs text-muted-foreground">{`${s.couponCode} · ${discountOf({ percentBps: s.discountBps, amountMinor: s.discountMinor, currency: s.currency })}`}</span>
        )}
      </span>
    ),
  },
  {
    id: 'status',
    label: msg('Status'),
    cell: (s: Subscription) => {
      if (s.status !== 'active') return <Status tone="plain">{tr('Ended')}</Status>
      // The day itself is billed.
      if (s.trialEndsOn && s.trialEndsOn > new Date().toISOString().slice(0, 10)) return <Status tone="info">{tr('Trial until {day}', { day: date(s.trialEndsOn) })}</Status>
      return <Status tone="good">{tr('Running')}</Status>
    },
  },
  { id: 'createdAt', label: msg('Since'), sortable: true, cell: (s: Subscription) => date(s.startedOn) },
  { id: 'periodEnd', label: msg('Next billed'), sortable: true, cell: (s: Subscription) => (s.status === 'active' ? date(s.periodEnd) : '—') },
]

/** Puts a team on a plan; with `current`, another plan for the team of that subscription. */
function SubscribeDialog({ current, open, onOpenChange }: { current?: Subscription; open: boolean; onOpenChange: (open: boolean) => void }) {
  const changed = useBillingChanged()
  const plans = usePlans(open)
  useSayWhenItFails(open, plans.error)
  const offered = (plans.data ?? []).filter((p) => p.active && p.id !== current?.planId)
  return (
    <FormDialog
      open={open && plans.data !== undefined}
      onOpenChange={onOpenChange}
      title={current ? tr('Change the plan of {teamName}', { teamName: current.teamName }) : tr('Put a team on a plan')}
      description={tr('The first period is billed at once, unless the plan is free or begins with a free trial. A plan the team is on ends, and what remains of a period it was billed for becomes credit.')}
      submitLabel={current ? tr('Change plan') : tr('Start plan')}
      schema={z.object({
        teamId: z.string().min(1, msg('Choose a team.')), planId: z.string().min(1, msg('Choose a plan.')), startsOn: z.string(),
        couponCode: z.string().trim().max(30, msg('Use at most 30 characters.')), withoutTrial: z.boolean(),
      })}
      defaultValues={{ teamId: current?.teamId ?? '', planId: '', startsOn: '', couponCode: '', withoutTrial: false }}
      onSubmit={async (input) => {
        const started = await billingAdminApi.subscribe(input)
        toast.success(tr('The {planName} plan has started.', { planName: started.planName }))
        await changed()
      }}
    >
      {!current && <TeamField />}
      <SelectField name="planId" label={tr('Plan')} options={offered.map((p) => ({ value: p.id, label: `${p.name} · ${priceOf(p)}` }))} />
      <TextField name="startsOn" label={tr('Start date')} type="date" description={tr('Today if left empty; at most 31 days back.')} />
      <TextField name="couponCode" label={tr('Coupon code')} autoComplete="off" description={tr('Optional.')} />
      {!current && <CheckboxField name="withoutTrial" label={tr('Bill from the start, without a free trial')} />}
    </FormDialog>
  )
}

export default function SubscriptionsPage() {
  const can = useCan()
  const changed = useBillingChanged()
  const [open, setOpen] = useState(false)
  const [current, setCurrent] = useState<Subscription | undefined>()
  const mayChange = can(billingMay.updateSubscriptions)
  const subscribe = (of?: Subscription) => {
    setCurrent(of)
    setOpen(true)
  }
  const running = (s: Subscription) => s.status === 'active'
  const list = defineList<Subscription>({
    key: 'billing-subscriptions',
    fetch: billingAdminApi.subscriptions,
    id: (s) => s.id,
    name: (s) => s.teamName,
    defaultSort: '-createdAt',
    search: tr('Search by team'),
    empty: tr('No team is on a plan yet'),
    columns,
    filters: [{ name: 'status', label: tr('Status'), options: [{ value: 'active', label: tr('Running') }, { value: 'cancelled', label: tr('Ended') }] }],
    actions: mayChange
      ? [
          { id: 'change', label: tr('Change plan'), icon: ArrowLeftRightIcon, available: running, run: ([s]) => subscribe(s) },
          {
            id: 'end',
            label: tr('End plan'),
            icon: BanIcon,
            destructive: true,
            available: running,
            confirm: ([s]) => ({
              title: tr('End the plan of {name}?', { name: s.teamName }),
              description: tr('It is not billed again. Invoices already issued stay owed.'),
              action: tr('End plan'),
            }),
            run: async ([s]) => {
              try {
                await billingAdminApi.cancelSubscription(s.id)
              } finally {
                await changed()
              }
            },
            done: ([s]) => tr('The plan of {teamName} has ended.', { teamName: s.teamName }),
          },
        ]
      : undefined,
  })
  return (
    <ListPage
      title={tr('Subscriptions')}
      description={tr('Which team is on which plan.')}
      list={list}
      create={mayChange ? { label: tr('Put a team on a plan'), onClick: () => subscribe() } : undefined}
    >
      <SubscribeDialog key={current?.id ?? 'new'} current={current} open={open} onOpenChange={setOpen} />
    </ListPage>
  )
}
