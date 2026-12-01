// The emails and text messages the application sent or means to send. What one said is not kept readable.
import { InfoIcon } from 'lucide-react'
import { useState } from 'react'

import { type Delivery, deliveriesApi } from '@/api'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { when } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'

const states = {
  pending: ['warn', msg('Waiting')],
  sending: ['info', msg('Being sent')],
  sent: ['good', msg('Sent')],
  failed: ['bad', msg('Failed')],
  skipped: ['plain', msg('Not sent')],
} as const
const channels = { email: msg('Email'), sms: msg('Text message'), push: msg('Browser') }

const options = (names: Record<string, string>) => Object.entries(names).map(([value, label]) => ({ value, label }))

const columns = [
  { id: 'createdAt', label: msg('When'), sortable: true, always: true, cell: (d: Delivery) => <span className="whitespace-nowrap">{when(d.createdAt)}</span> },
  {
    id: 'to', label: msg('To'), cell: (d: Delivery) => (
      <span className="grid whitespace-normal break-all">
        {d.userName && <span className="font-medium">{d.userName}</span>}
        <span className="text-muted-foreground">{d.destination}</span>
      </span>
    ),
  },
  { id: 'name', label: msg('Message'), cell: (d: Delivery) => <span className="whitespace-normal">{tr(d.name)}</span> },
  { id: 'channel', label: msg('Channel'), cell: (d: Delivery) => tr(channels[d.channel]) },
  { id: 'status', label: msg('Status'), cell: (d: Delivery) => <Status tone={states[d.status][0]}>{states[d.status][1]}</Status> },
  { id: 'attempts', label: msg('Tries'), cell: (d: Delivery) => d.attempts },
]

function Details({ delivery, onClose }: { delivery: Delivery | null; onClose: () => void }) {
  const facts: [string, string][] = delivery
    ? [
        [tr('To'), delivery.destination], [tr('Status'), tr(states[delivery.status][1])], [tr('Tries'), String(delivery.attempts)],
        [tr('Sent'), delivery.sentAt ? when(delivery.sentAt) : ''], [tr('What went wrong'), delivery.lastError],
      ]
    : []
  return (
    <Dialog open={delivery !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{delivery && tr(delivery.name)}</DialogTitle>
          <DialogDescription>{delivery && when(delivery.createdAt)}</DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5">
          {facts.filter(([, value]) => value).map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="break-words">{value}</dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  )
}

export default function MessagesPage() {
  const [shown, setShown] = useState<Delivery | null>(null)
  const list = defineList<Delivery>({
    key: 'deliveries',
    fetch: deliveriesApi.list,
    id: (d) => d.id,
    name: (d) => tr('the message to {to}', { to: d.destination }),
    defaultSort: '-createdAt',
    search: tr('Search by address or name'),
    empty: tr('Nothing has been sent yet'),
    columns,
    filters: [
      { name: 'status', label: tr('Status'), options: Object.entries(states).map(([value, [, label]]) => ({ value, label })) },
      { name: 'channel', label: tr('Channel'), options: options(channels) },
    ],
    actions: [{ id: 'details', label: tr('Details'), icon: InfoIcon, run: ([d]) => setShown(d) }],
  })
  return (
    <ListPage title={tr('Sent messages')} description={tr('Emails and text messages, and whether they went. What they said is not shown.')} list={list}>
      <Details delivery={shown} onClose={() => setShown(null)} />
    </ListPage>
  )
}
