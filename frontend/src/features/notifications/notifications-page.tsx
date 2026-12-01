// Everything one has been told: the inbox, the unread, and what was put away.
import { ArchiveIcon, ArchiveRestoreIcon, CheckCheckIcon, ExternalLinkIcon, MailIcon, MailOpenIcon, Settings2Icon, Trash2Icon } from 'lucide-react'
import { Link, useSearchParams } from 'react-router-dom'

import { type Notice, type NotificationChange, notificationsApi } from '@/api'
import type { Action } from '@/components/app/actions'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { Button, buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { categoryNames, noticeKey, useFollow, useNoticesChanged, useUnread } from '@/features/notifications/model'
import { messageOf, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'

const tabs = [
  { id: 'inbox', label: msg('Inbox'), status: '', empty: msg('Nothing here yet') },
  { id: 'unread', label: msg('Unread'), status: 'unread', empty: msg('You have read everything') },
  { id: 'archived', label: msg('Archived'), status: 'archived', empty: msg('Nothing is archived') },
]

function Title({ notice }: { notice: Notice }) {
  const follow = useFollow()
  const weight = notice.read ? undefined : 'font-semibold'
  // Wide enough to read on a phone, where the table scrolls.
  return (
    <span className="grid min-w-56 gap-0.5 whitespace-normal">
      <span className="flex flex-wrap items-center gap-2">
        {notice.link ? (
          // The link goes there itself; following it only has to mark it read.
          <Link to={notice.link} onClick={() => void follow({ ...notice, link: null })} className={cn(weight, 'hover:underline')}>{notice.title}</Link>
        ) : (
          <span className={weight}>{notice.title}</span>
        )}
        {!notice.read && <Status tone="info">{tr('New')}</Status>}
      </span>
      <span className="font-normal text-muted-foreground">{notice.body}</span>
    </span>
  )
}

const columns = [
  { id: 'title', label: msg('Notification'), always: true, cell: (n: Notice) => <Title notice={n} /> },
  { id: 'category', label: msg('About'), cell: (n: Notice) => tr(categoryNames()[n.category] ?? n.category) },
  { id: 'createdAt', label: msg('When'), sortable: true, cell: (n: Notice) => when(n.createdAt) },
]

const amount = (rows: Notice[]) => (rows.length === 1 ? tr('The notification is') : tr('{count} notifications are', { count: rows.length }))

export default function NotificationsPage() {
  const [address] = useSearchParams()
  const tab = tabs.find((t) => t.id === address.get('tab')) ?? tabs[0]
  const changed = useNoticesChanged()
  const follow = useFollow()
  const unread = useUnread().data ?? 0

  /** Does one thing to the rows, then reads everything again: the count at the bell may differ. */
  const change = (what: NotificationChange) => async (rows: Notice[]) => {
    try {
      await notificationsApi.change(what, rows.map((n) => n.id))
    } finally {
      await changed()
    }
  }
  const actions: Action<Notice>[] = [
    { id: 'open', label: tr('Open'), icon: ExternalLinkIcon, available: (n) => n.link !== null, run: ([n]) => follow(n) },
    { id: 'read', label: tr('Mark as read'), icon: MailOpenIcon, bulk: true, available: (n) => !n.read, run: change('read') },
    { id: 'unread', label: tr('Mark as unread'), icon: MailIcon, bulk: true, available: (n) => n.read && !n.archived, run: change('unread') },
    {
      id: 'archive', label: tr('Archive'), icon: ArchiveIcon, bulk: true, available: (n) => !n.archived, run: change('archive'),
      done: (rows) => tr('{value} archived.', { value: amount(rows) }),
    },
    {
      id: 'restore', label: tr('Move to inbox'), icon: ArchiveRestoreIcon, bulk: true, available: (n) => n.archived, run: change('restore'),
      done: (rows) => tr('{value} back in the inbox.', { value: amount(rows) }),
    },
    {
      id: 'delete', label: tr('Delete'), icon: Trash2Icon, bulk: true, destructive: true,
      confirm: (rows) => ({ title: rows.length === 1 ? tr('Delete this notification?') : tr('Delete {count} notifications?', { count: rows.length }), description: tr('This cannot be undone.'), action: tr('Delete') }),
      run: change('delete'),
      done: (rows) => tr('{value} deleted.', { value: amount(rows) }),
    },
  ]

  const list = defineList<Notice>({
    key: `${noticeKey}:${tab.id}`,
    fetch: (params) => notificationsApi.list({ ...params, filters: { ...params.filters, status: tab.status } }),
    id: (n) => n.id,
    name: (n) => n.title,
    defaultSort: '-createdAt',
    search: tr('Search notifications'),
    empty: tab.empty,
    columns,
    filters: [{ name: 'category', label: tr('About'), options: Object.entries(categoryNames()).map(([value, label]) => ({ value, label })) }],
    actions,
  })

  return (
    <ListPage
      // A tab starts afresh: nothing ticked or typed is carried over.
      key={tab.id}
      above={
        <Card className="gap-0 py-0">
          <TabLinks label={tr('Notification sections')} tabs={tabs} current={tab.id} to={(id) => (id === 'inbox' ? '/notifications' : `/notifications?tab=${id}`)} />
        </Card>
      }
      title={tr('Notifications')}
      description={tr('What has happened that concerns you.')}
      list={list}
      actions={
        <>
          <Button
            variant="outline"
            disabled={unread === 0}
            onClick={async () => {
              try {
                await notificationsApi.readAll()
              } catch (error) {
                toast.error(messageOf(error))
              }
              await changed()
            }}
          >
            <CheckCheckIcon />{tr('Mark all as read')}</Button>
          <Link to="/settings/notifications" className={buttonVariants({ variant: 'outline' })}>
            <Settings2Icon />{tr('Preferences')}</Link>
        </>
      }
    />
  )
}
