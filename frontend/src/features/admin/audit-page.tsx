// The record of what happened, which nothing can change.
import { InfoIcon, XIcon } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import { type AuditEntry, auditApi } from '@/api'
import { Download } from '@/components/app/download'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { useListState } from '@/components/app/list-state'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { when } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { named } from '@/core/modules'

const categories = [
  { value: 'security', label: msg('Security') }, { value: 'account', label: msg('Accounts') }, { value: 'team', label: msg('Teams') },
  ...Object.entries(named('auditCategories')).map(([value, label]) => ({ value, label })),
  { value: 'admin', label: msg('Administration') },
]

const periods = [{ value: '1', label: msg('Since yesterday') }, { value: '7', label: msg('Last 7 days') }, { value: '30', label: msg('Last 30 days') }]

/** The day so many days ago, in UTC, as the server reads days. */
const daysAgo = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString().slice(0, 10)

const columns = [
  { id: 'at', label: msg('When'), sortable: true, always: true, cell: (e: AuditEntry) => <span className="whitespace-nowrap">{when(e.at)}</span> },
  { id: 'actor', label: msg('Who'), cell: (e: AuditEntry) => e.actor || tr('The system') },
  { id: 'action', label: msg('What'), cell: (e: AuditEntry) => <span className="whitespace-normal">{tr(e.description)}</span> },
  { id: 'target', label: msg('On'), cell: (e: AuditEntry) => e.targetName || '—' },
  { id: 'team', label: msg('Team'), cell: (e: AuditEntry) => e.teamName || '—' },
  { id: 'ip', label: msg('Address'), cell: (e: AuditEntry) => e.ip || '—' },
]

function Entry({ entry, onClose }: { entry: AuditEntry | null; onClose: () => void }) {
  const facts: [string, string][] = entry
    ? [
        [tr('When'), when(entry.at)], [tr('Who'), entry.actor || tr('The system')], [tr('Action'), tr(entry.action)],
        [tr('On'), [entry.targetType, entry.targetName || entry.targetId].filter(Boolean).join(': ')], [tr('Team'), entry.teamName],
        [tr('Address'), entry.ip], [tr('Device'), entry.device],
      ]
    : []
  return (
    <Dialog open={entry !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{tr('Entry')}</DialogTitle>
          <DialogDescription>{entry && tr(entry.description)}</DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5">
          {facts.filter(([, value]) => value).map(([label, value]) => (
            <div key={label} className="contents">
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="break-words">{value}</dd>
            </div>
          ))}
        </dl>
        {entry && Object.keys(entry.metadata).length > 0 && (
          <pre aria-label={tr('Details recorded')} className="max-h-64 overflow-auto rounded-lg bg-muted p-3 text-xs whitespace-pre-wrap break-all">
            {JSON.stringify(entry.metadata, null, 2)}
          </pre>
        )}
      </DialogContent>
    </Dialog>
  )
}

export default function AuditPage() {
  const [address, setAddress] = useSearchParams()
  // Set by links from a person's page.
  const userId = address.get('userId') ?? ''
  const [shown, setShown] = useState<AuditEntry | null>(null)
  /** What the server is asked for: a period becomes the day it starts. */
  const asked = ({ period, ...filters }: Record<string, string>) =>
    ({ ...filters, ...(period ? { from: daysAgo(Number(period)) } : {}), ...(userId ? { userId } : {}) })
  const list = defineList<AuditEntry>({
    key: userId ? `audit:${userId}` : 'audit',
    fetch: ({ filters, ...params }) => auditApi.list({ ...params, filters: asked(filters) }),
    id: (e) => e.id,
    name: (e) => tr('the entry of {when}', { when: when(e.at) }),
    defaultSort: '-at',
    search: tr('Search actions, people and teams'),
    empty: tr('Nothing recorded yet'),
    columns,
    filters: [{ name: 'category', label: tr('Kind'), options: categories }, { name: 'period', label: tr('Period'), options: periods }],
    actions: [{ id: 'details', label: tr('Details'), icon: InfoIcon, run: ([e]) => setShown(e) }],
  })
  const { search, filters } = useListState(list)
  return (
    <ListPage
      title={tr('Audit log')}
      description={userId ? tr('What one person did, and what was done to their account.') : tr('What happened, and who did it. Entries cannot be changed.')}
      list={list}
      actions={
        <>
          {userId && (
            <Button variant="outline" onClick={() => setAddress({}, { replace: true })}>
              <XIcon />{tr('Show everyone')}</Button>
          )}
          <Download
            label={tr('Export')}
            name={tr('Export what is shown as a file')}
            url={auditApi.exportUrl(search, asked(filters))}
            check={() => auditApi.list({ page: 1, pageSize: 10, sort: '-at', search, filters: asked(filters) })}
          />
        </>
      }
    >
      <Entry entry={shown} onClose={() => setShown(null)} />
    </ListPage>
  )
}
