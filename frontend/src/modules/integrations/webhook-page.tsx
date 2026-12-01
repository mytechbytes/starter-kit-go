// One webhook: what it is, what can be done with it, and what was sent to it.
import { useQueryClient } from '@tanstack/react-query'
import {
  ActivityIcon, ClockIcon, EyeIcon, KeyRoundIcon, LinkIcon, ListChecksIcon, PencilIcon, PowerIcon, RefreshCwIcon, SendIcon, Trash2Icon, UserIcon,
} from 'lucide-react'
import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'

import { type TeamDetail } from '@/api'
import { confirm } from '@/components/app/confirm'
import { Facts } from '@/components/app/details'
import { FormDialog } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { TeamNav, WithTeam } from '@/features/teams/team-frame'
import { messageOf, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Webhook, type WebhookDelivery, type Webhooks, webhooksApi } from './api'
import { HookStanding, type Secret, SecretDialog, eventName, secretNote, useWebhooks, webhooksKey } from './model'
import { integrationsMay } from './permissions'
import { WebhookDialog } from './webhook-form'

const outcomes = {
  pending: { tone: 'info', label: msg('Waiting') },
  sending: { tone: 'info', label: msg('Sending') },
  sent: { tone: 'good', label: msg('Delivered') },
  failed: { tone: 'bad', label: msg('Given up') },
  skipped: { tone: 'plain', label: msg('Not sent') },
} as const

/** Why the server says a delivery did not arrive, in a sentence. */
const reasons: Record<string, string> = {
  'the team is gone': msg('The team is gone.'),
  'integrations are switched off': msg('API keys and webhooks were switched off.'),
  'the webhook is switched off': msg('The webhook was switched off.'),
  'whoever set the webhook up can no longer do so': msg('Whoever set the webhook up could no longer do so.'),
  'the address may not be called': msg('The address may not be called.'),
  'the address cannot be used': msg('The address cannot be used.'),
  'the address leads into a private network': msg('The address leads into a private network.'),
  'no answer in time': msg('No answer in time.'),
  'could not connect': msg('Could not connect.'),
}

const reasonOf = (d: WebhookDelivery) =>
  d.responseStatus !== null ? tr('Answered {status}.', { status: d.responseStatus }) : d.lastError ? tr(reasons[d.lastError] ?? d.lastError) : '—'

const columns = [
  {
    id: 'event',
    label: msg('Event'),
    always: true,
    cell: (d: WebhookDelivery) => (
      <span className="grid">
        <span className="font-medium">{eventName(d.event)}</span>
        <span className="font-mono text-xs text-muted-foreground">{d.event}</span>
      </span>
    ),
  },
  { id: 'status', label: msg('Status'), cell: (d: WebhookDelivery) => <Status tone={outcomes[d.status].tone}>{tr(outcomes[d.status].label)}</Status> },
  { id: 'result', label: msg('Result'), cell: reasonOf },
  { id: 'attempts', label: msg('Tries'), cell: (d: WebhookDelivery) => d.attempts },
  { id: 'createdAt', label: msg('Happened'), cell: (d: WebhookDelivery) => when(d.createdAt) },
  { id: 'nextAttemptAt', label: msg('Next try'), cell: (d: WebhookDelivery) => (d.nextAttemptAt ? when(d.nextAttemptAt) : '—') },
]

function One({ team, hook, data }: { team: TeamDetail; hook: Webhook; data: Webhooks }) {
  const client = useQueryClient()
  const navigate = useNavigate()
  const overview = useOverview()
  const [asking, setAsking] = useState<'edit' | 'secret' | null>(null)
  const [secret, setSecret] = useState<Secret | null>(null)
  const [shown, setShown] = useState<WebhookDelivery | null>(null)
  const mayUpdate = team.permissions.includes(integrationsMay.updateWebhooks)
  const changeable = mayUpdate && !team.archivedAt
  const listKey = `webhook-deliveries:${hook.id}`
  const reload = () => client.invalidateQueries({ queryKey: webhooksKey(team.id) })

  /** The worker sends within seconds: look again then. */
  const lookSoon = () => {
    for (const wait of [0, 4000, 12_000]) setTimeout(() => void client.invalidateQueries({ queryKey: [listKey] }), wait)
  }
  const attempt = async (work: () => Promise<unknown>, said: string) => {
    try {
      await work()
      toast.success(said)
    } catch (error) {
      toast.error(messageOf(error))
    }
    await reload()
  }
  const remove = async () => {
    const sure = await confirm({
      title: tr('Delete this webhook?'),
      description: tr('Nothing more is sent to it, and its history goes. This cannot be undone.'),
      action: tr('Delete'),
      destructive: true,
    })
    if (!sure) return
    try {
      await webhooksApi.remove(team.id, hook.id)
    } catch (error) {
      toast.error(messageOf(error))
      return
    }
    toast.success(tr('The webhook is deleted.'))
    navigate(`/teams/${team.id}/webhooks`)
    await reload()
  }

  const list = defineList<WebhookDelivery>({
    key: listKey,
    fetch: (params) => webhooksApi.deliveries(team.id, hook.id, params),
    id: (d) => d.id,
    name: (d) => `${eventName(d.event)}, ${when(d.createdAt)}`,
    defaultSort: '-createdAt',
    empty: tr('Nothing sent yet'),
    columns,
    actions: [
      { id: 'view', label: tr('See what was sent'), icon: EyeIcon, available: (d) => d.payload !== null, run: ([d]) => setShown(d) },
      ...(changeable
        ? [
            {
              id: 'again',
              label: tr('Send again'),
              icon: RefreshCwIcon,
              run: async ([d]: WebhookDelivery[]) => {
                await webhooksApi.again(team.id, hook.id, d.id)
                lookSoon()
              },
              done: () => tr('Queued to be sent again.'),
            },
          ]
        : []),
    ],
  })

  return (
    <ListPage
      above={
        <>
          <TeamNav team={team} current="webhooks" />
          <PageHeader title={hook.description || tr('Webhook')} back={{ to: `/teams/${team.id}/webhooks`, label: tr('Webhooks') }} />
          <Card>
            <CardContent className="grid gap-5">
              <Facts
                title={tr('Details')}
                facts={[
                  { icon: LinkIcon, label: msg('Address'), value: <span className="break-all">{hook.url}</span> },
                  { icon: ActivityIcon, label: msg('Status'), value: <HookStanding hook={hook} /> },
                  { icon: ListChecksIcon, label: msg('Events'), value: hook.events.map(eventName).join(', ') },
                  { icon: UserIcon, label: msg('Set up by'), value: hook.keptBy },
                  { icon: ClockIcon, label: msg('Changed'), value: when(hook.updatedAt) },
                ]}
              />
              {hook.enabled && hook.stopped && (
                <Problem>{tr('Whoever set this up can no longer do so, and nothing is sent. Save it again to take it over.')}</Problem>
              )}
              {mayUpdate && (
                <div className="flex flex-wrap gap-2">
                  {changeable && (
                    <>
                      <Button variant="outline" onClick={() => setAsking('edit')}><PencilIcon />{tr('Edit')}</Button>
                      <Button
                        variant="outline"
                        disabled={!hook.enabled || hook.stopped}
                        onClick={() => void attempt(async () => { await webhooksApi.test(team.id, hook.id); lookSoon() }, tr('A test message is on its way.'))}
                      ><SendIcon />{tr('Send a test')}</Button>
                      <Button
                        variant="outline"
                        onClick={() =>
                          void attempt(() => webhooksApi.save(team.id, hook.id, { enabled: !hook.enabled }), hook.enabled ? tr('Switched off.') : tr('Switched on.'))
                        }
                      ><PowerIcon />{hook.enabled ? tr('Switch off') : tr('Switch on')}</Button>
                      {hook.enabled && hook.stopped && (
                        <Button onClick={() => void attempt(() => webhooksApi.save(team.id, hook.id, { enabled: true }), tr('The webhook is saved.'))}>
                          {tr('Take over')}</Button>
                      )}
                      <Button variant="outline" onClick={() => setAsking('secret')}><KeyRoundIcon />{tr('New secret')}</Button>
                    </>
                  )}
                  <Button variant="ghost" onClick={() => void remove()}><Trash2Icon />{tr('Delete')}</Button>
                </div>
              )}
            </CardContent>
          </Card>
        </>
      }
      section
      title={tr('Deliveries')}
      description={tr('What was sent, newest first. Kept for 30 days.')}
      list={list}
    >
      <WebhookDialog team={team} hook={hook} offered={data.events} open={asking === 'edit'} onOpenChange={(open) => setAsking(open ? 'edit' : null)} onSaved={reload} />
      {overview.data && (
        <FormDialog
          open={asking === 'secret'}
          onOpenChange={(open) => setAsking(open ? 'secret' : null)}
          title={tr('Make a new signing secret?')}
          description={tr('The old one stops being used at once. Give your system the new one.')}
          submitLabel={tr('Make a new secret')}
          destructive
          schema={z.object({ currentPassword: proofRule(overview.data) })}
          defaultValues={{ currentPassword: '' }}
          onSubmit={async (input) => {
            const made = await webhooksApi.newSecret(team.id, hook.id, input)
            setTimeout(() => setSecret({ title: tr('Signing secret'), note: secretNote(), value: made.secret }))
            await reload()
          }}
        >
          <ProofField overview={overview.data} />
        </FormDialog>
      )}
      <SecretDialog secret={secret} onDone={() => setSecret(null)} />
      <Dialog open={shown !== null} onOpenChange={(open) => !open && setShown(null)}>
        <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{tr('What was sent')}</DialogTitle>
            <DialogDescription>{shown && eventName(shown.event)}</DialogDescription>
          </DialogHeader>
          <pre className="overflow-x-auto rounded-lg bg-muted p-3 font-mono text-xs">{JSON.stringify(shown?.payload, null, 2)}</pre>
        </DialogContent>
      </Dialog>
    </ListPage>
  )
}

function Page({ team }: { team: TeamDetail }) {
  const { webhookId } = useParams()
  const { data, error, refetch } = useWebhooks(team.id)
  const hook = data?.items.find((h) => h.id === webhookId)
  if (data && hook) return <One key={hook.id} team={team} hook={hook} data={data} />
  return (
    <>
      <TeamNav team={team} current="webhooks" />
      <PageHeader title={tr('Webhook')} back={{ to: `/teams/${team.id}/webhooks`, label: tr('Webhooks') }} />
      {error ? <Problem retry={() => void refetch()}>{messageOf(error)}</Problem> : data ? <Problem>{tr('There is no such webhook.')}</Problem> : <Skeleton className="h-96" />}
    </>
  )
}

export default function WebhookPage() {
  return <WithTeam needs={integrationsMay.viewWebhooks}>{(team) => <Page team={team} />}</WithTeam>
}
