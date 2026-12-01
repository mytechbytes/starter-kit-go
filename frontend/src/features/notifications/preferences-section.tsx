// What one receives: for each kind of news, a switch for each way it can come. Saved as soon as it is flipped.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router-dom'

import { type NotificationPreferences, notificationsApi } from '@/api'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { channelNames, noticeKey } from '@/features/notifications/model'
import { PushDevices } from '@/features/notifications/push'
import { bigSwitch } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg, tr, trx } from '@/lib/i18n'

type Category = NotificationPreferences['categories'][number]
type Box = Category['channels'][number]

const key = [noticeKey, 'preferences']

function Choice({ category, box }: { category: Category; box: Box }) {
  const client = useQueryClient()
  // What was just chosen shows while it is saved; a refusal puts it back.
  const [saving, setSaving] = useState<boolean | null>(null)
  const needs = { sms: msg('Needs a mobile number'), email: msg('Needs an email address'), push: msg('Needs a device'), in_app: '' }
  const why = box.locked ? tr('Always on') : box.unavailable && needs[box.channel] ? tr(needs[box.channel]) : ''
  return (
    <label className="grid justify-items-center gap-1.5 text-center text-xs text-muted-foreground">
      <span>{tr(channelNames[box.channel])}</span>
      <Switch
        aria-label={`${tr(category.label)}: ${tr(channelNames[box.channel])}`}
        className={bigSwitch}
        checked={saving ?? (box.enabled && !box.unavailable)}
        disabled={box.locked || box.unavailable || saving !== null}
        onCheckedChange={async (enabled) => {
          setSaving(enabled)
          try {
            client.setQueryData(key, await notificationsApi.choose([{ category: category.key, channel: box.channel, enabled }]))
          } catch (error) {
            toast.error(messageOf(error))
          }
          setSaving(null)
        }}
      />
      <span className="min-h-4">{why}</span>
    </label>
  )
}

export function NotificationsSection() {
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: notificationsApi.preferences })
  return (
    <SettingsPanel
      title={tr('Notifications')}
      note={<>{trx('What we tell you, and how. {link}.', { link: <Link to="/notifications" className="font-medium text-primary-strong hover:underline">{tr('See your notifications')}</Link> })}</>}
    >
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="my-4 h-48" />
      ) : (
        <>
          <PushDevices />
          {data.categories.map((category) => (
            <SettingRow key={category.key} title={tr(category.label)} description={tr(category.description)}>
              <div className="flex flex-wrap items-start gap-x-6 gap-y-3">
                {category.channels.map((box) => <Choice key={box.channel} category={category} box={box} />)}
              </div>
            </SettingRow>
          ))}
        </>
      )}
    </SettingsPanel>
  )
}
