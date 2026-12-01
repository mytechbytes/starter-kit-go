// Messages to everyone, or to those with one role, shown inside the application between two dates.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'

import { rolesApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { inReaders } from '@/components/app/banners'
import { FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { defineList } from '@/components/app/list'
import { ListPage } from '@/components/app/list-page'
import { Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { useOfferedLanguages } from '@/features/language/model'
import { roleKey } from '@/features/roles/model'
import { fromInput, toInput, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type AdminAnnouncement, announcementsApi } from './api'
import { announcementsKey } from './notice'
import { announcementsMay } from './permissions'

const listKey = [...announcementsKey, 'all'].join('-')
const everyone = 'everyone'

function Standing({ of }: { of: AdminAnnouncement }) {
  const now = Date.now()
  if (new Date(of.startsAt).getTime() > now) return <Status tone="info">{tr('Scheduled')}</Status>
  if (of.endsAt && new Date(of.endsAt).getTime() <= now) return <Status tone="plain">{tr('Over')}</Status>
  return <Status tone="good">{tr('Showing')}</Status>
}

const titleOf = (a: AdminAnnouncement) => inReaders(a.texts)?.title ?? ''

const columns = [
  {
    id: 'title',
    label: msg('Announcement'),
    always: true,
    cell: (a: AdminAnnouncement) => (
      <span className="grid">
        <span className="font-medium">{titleOf(a)}</span>
        <span className="max-w-xs truncate font-normal text-muted-foreground">{inReaders(a.texts)?.body}</span>
      </span>
    ),
  },
  { id: 'audience', label: msg('For'), cell: (a: AdminAnnouncement) => (a.roleId ? tr(a.roleName) : tr('Everyone')) },
  { id: 'level', label: msg('Kind'), cell: (a: AdminAnnouncement) => (a.level === 'warning' ? tr('Warning') : tr('Information')) },
  { id: 'startsAt', label: msg('From'), sortable: true, cell: (a: AdminAnnouncement) => when(a.startsAt) },
  { id: 'endsAt', label: msg('Until'), cell: (a: AdminAnnouncement) => (a.endsAt ? when(a.endsAt) : tr('Removed by hand')) },
  { id: 'standing', label: msg('Status'), cell: (a: AdminAnnouncement) => <Standing of={a} /> },
]

const wording = z.object({
  title: z.string().trim().max(120, msg('Use at most 120 characters.')),
  body: z.string().trim().max(1000, msg('Use at most 1,000 characters.')),
})

const rules = z
  .object({
    level: z.enum(['info', 'warning']),
    roleId: z.string(),
    startsAt: z.string(),
    endsAt: z.string(),
    texts: z.record(z.string(), wording),
  })
  .superRefine(({ texts }, context) => {
    // English is what is shown where there is nothing else; another language needs both parts or neither.
    for (const [language, text] of Object.entries(texts)) {
      if (language !== 'en' && !text.title && !text.body) continue
      if (!text.title) context.addIssue({ code: 'custom', path: ['texts', language, 'title'], message: msg('Enter a title.') })
      if (!text.body) context.addIssue({ code: 'custom', path: ['texts', language, 'body'], message: msg('Enter the text.') })
    }
  })

/** Publishes an announcement, or changes the one given. */
function AnnouncementDialog({ announcement, open, onOpenChange }: { announcement?: AdminAnnouncement; open: boolean; onOpenChange: (open: boolean) => void }) {
  const client = useQueryClient()
  const mayChoose = useCan()(may.viewRoles)
  const languages = useOfferedLanguages().data?.languages ?? []
  const roles = useQuery({ queryKey: [roleKey, 'all', 'platform'], queryFn: () => rolesApi.all('platform'), enabled: open && mayChoose })
  const audiences = [{ value: everyone, label: tr('Everyone') }, ...(roles.data ?? []).map((r) => ({ value: r.id, label: tr(r.name) }))]
  // The chosen role stays listed even for someone who may not see the others.
  if (announcement?.roleId && !audiences.some((a) => a.value === announcement.roleId)) {
    audiences.push({ value: announcement.roleId, label: tr(announcement.roleName) })
  }
  return (
    <FormDialog
      open={open && languages.length > 0 && (!mayChoose || !roles.isPending)}
      onOpenChange={onOpenChange}
      title={announcement ? tr('Change the announcement') : tr('New announcement')}
      description={announcement ? tr('Those who put it away do not see it again. Publish a new one for news.') : tr('It shows inside the application. Nothing is emailed.')}
      submitLabel={announcement ? msg('Save') : msg('Publish')}
      schema={rules}
      defaultValues={{
        level: announcement?.level ?? ('info' as const),
        roleId: announcement?.roleId ?? everyone,
        startsAt: toInput(announcement?.startsAt),
        endsAt: toInput(announcement?.endsAt),
        texts: Object.fromEntries(languages.map((l) => [l.code, announcement?.texts[l.code] ?? { title: '', body: '' }])),
      }}
      onSubmit={async (input) => {
        // Wording in a language no longer offered is kept as it was.
        const texts = { ...announcement?.texts, ...input.texts }
        const body = {
          level: input.level,
          roleId: input.roleId === everyone ? null : input.roleId,
          startsAt: fromInput(input.startsAt),
          endsAt: fromInput(input.endsAt),
          texts,
        }
        if (announcement) await announcementsApi.change(announcement.id, body)
        else await announcementsApi.publish(body)
        toast.success(announcement ? tr('The announcement is saved.') : tr('The announcement is published.'))
        await Promise.all([client.invalidateQueries({ queryKey: [listKey] }), client.invalidateQueries({ queryKey: announcementsKey })])
      }}
    >
      {languages.map((l) => (
        <div key={l.code} className="grid gap-3">
          <TextField name={`texts.${l.code}.title`} label={tr('Title in {language}', { language: l.nativeName })} lang={l.code} autoComplete="off" />
          <TextAreaField name={`texts.${l.code}.body`} label={tr('Text in {language}', { language: l.nativeName })} lang={l.code} rows={3} />
        </div>
      ))}
      <SelectField name="roleId" label={tr('For')} options={audiences} />
      <SelectField name="level" label={tr('Kind')} options={[{ value: 'info', label: tr('Information') }, { value: 'warning', label: tr('Warning') }]} />
      <TextField name="startsAt" type="datetime-local" label={tr('From')} description={tr('In this device’s time. Left empty, it shows at once.')} />
      <TextField name="endsAt" type="datetime-local" label={tr('Until')} description={tr('Left empty, it shows until it is removed.')} />
    </FormDialog>
  )
}

export default function AnnouncementsPage() {
  const client = useQueryClient()
  const mayChange = useCan()(announcementsMay.updateAnnouncements)
  const [editing, setEditing] = useState<AdminAnnouncement | undefined>()
  const [open, setOpen] = useState(false)
  const edit = (announcement?: AdminAnnouncement) => {
    setEditing(announcement)
    setOpen(true)
  }
  const list = defineList<AdminAnnouncement>({
    key: listKey,
    fetch: announcementsApi.list,
    id: (a) => a.id,
    name: titleOf,
    defaultSort: '-startsAt',
    empty: tr('No announcements yet'),
    columns,
    selectable: () => false,
    actions: mayChange
      ? [
          { id: 'edit', label: tr('Edit'), icon: PencilIcon, run: ([a]) => edit(a) },
          {
            id: 'remove',
            label: tr('Remove'),
            icon: Trash2Icon,
            destructive: true,
            confirm: ([a]) => ({ title: tr('Remove {name}?', { name: titleOf(a) }), description: tr('It stops showing at once.'), action: tr('Remove') }),
            run: async ([a]) => {
              await announcementsApi.remove(a.id)
              await Promise.all([client.invalidateQueries({ queryKey: [listKey] }), client.invalidateQueries({ queryKey: announcementsKey })])
            },
            done: ([a]) => tr('Removed {name}.', { name: titleOf(a) }),
          },
        ]
      : [],
  })
  return (
    <ListPage
      title={tr('Announcements')}
      description={tr('Messages to everyone, or to those with one role.')}
      actions={mayChange && <Button onClick={() => edit()}><PlusIcon />{tr('New announcement')}</Button>}
      list={list}
    >
      {/* Keyed, so that the form starts from the one chosen. */}
      <AnnouncementDialog key={editing?.id ?? 'new'} announcement={editing} open={open} onOpenChange={setOpen} />
    </ListPage>
  )
}
