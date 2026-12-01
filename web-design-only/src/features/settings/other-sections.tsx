import { useQuery, useQueryClient } from '@tanstack/react-query'
import { DownloadIcon } from 'lucide-react'
import { useState } from 'react'

import { type AccountPreferences, type Settings, profileApi, settingsApi } from '@/api'
import { Problem } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { useCan } from '@/auth/session'
import { profileKey } from '@/features/account/fields'
import { RowButton, ValueRow, bigSwitch } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

/** A row that is on or off, saved at once. */
function ToggleRow({ title, description, checked, disabled, onChange }: {
  title: string
  description: string
  checked: boolean
  disabled?: boolean
  onChange: (value: boolean) => Promise<unknown>
}) {
  // What was just chosen shows while it is saved; a refusal puts it back.
  const [saving, setSaving] = useState<boolean | null>(null)
  return (
    <SettingRow title={title} description={description}>
      <Switch
        aria-label={title}
        className={bigSwitch}
        checked={saving ?? checked}
        disabled={disabled || saving !== null}
        onCheckedChange={async (value) => {
          setSaving(value)
          try {
            await onChange(value)
          } catch (error) {
            toast.error(messageOf(error))
          }
          setSaving(null)
        }}
      />
    </SettingRow>
  )
}

const notices: { name: keyof AccountPreferences; title: string; description: string }[] = [
  { name: 'emailNotifications', title: 'Email notifications', description: 'Send me what happens in the workspace by email.' },
  { name: 'weeklySummary', title: 'Weekly summary', description: 'A report every Monday.' },
  { name: 'securityAlerts', title: 'Security alerts', description: 'Tell me about sign-ins from a new device and changes to my account.' },
]

export function NotificationsSection() {
  const client = useQueryClient()
  const key = [...profileKey, 'preferences']
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: profileApi.preferences })
  return (
    <SettingsPanel title="Notifications" note="What we send you.">
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="my-4 h-48" />
      ) : (
        notices.map((n) => (
          <ToggleRow
            key={n.name}
            title={n.title}
            description={n.description}
            checked={data[n.name]}
            onChange={async (value) => client.setQueryData(key, await profileApi.savePreferences({ ...data, [n.name]: value }))}
          />
        ))
      )}
    </SettingsPanel>
  )
}

const timezones = ['UTC', 'Asia/Kolkata', 'Asia/Singapore', 'Europe/London', 'Europe/Berlin', 'America/New_York', 'America/Los_Angeles']
const languages = [['en', 'English'], ['hi', 'Hindi'], ['es', 'Spanish'], ['fr', 'French'], ['ar', 'Arabic'], ['zh', 'Chinese']]

export function WorkspaceSection() {
  const client = useQueryClient()
  const mayChange = useCan()('settings.update')
  const { data, error, refetch } = useQuery({ queryKey: ['settings'], queryFn: settingsApi.get })

  const save = async (patch: Partial<Settings>) => {
    client.setQueryData(['settings'], await settingsApi.save({ ...data!, ...patch }))
    await client.invalidateQueries({ queryKey: ['auth-config'] })
    toast.success('Settings saved.')
  }
  const editable = (field: keyof Settings) => (mayChange ? (value: string) => save({ [field]: value }) : undefined)

  return (
    <SettingsPanel title="Workspace" note={mayChange ? 'How this workspace works, for everyone.' : 'You can look at these settings, not change them.'}>
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="my-4 h-72" />
      ) : (
        <>
          <ValueRow title="Workspace name" description="Shown to everyone here." value={data.workspaceName} rules={z.string().trim().min(1, 'Enter a name.').max(80, 'Use at most 80 characters.')} onSave={editable('workspaceName')} />
          <ValueRow title="Support email" description="Where people write for help." value={data.supportEmail} type="email" rules={z.email('Enter a valid email address.')} onSave={editable('supportEmail')} />
          <ValueRow title="Time zone" description="For dates in reports." value={data.timezone} rules={z.string()} options={[...new Set([data.timezone, ...timezones])].map((zone) => ({ value: zone, label: zone }))} onSave={editable('timezone')} />
          <ValueRow title="Language" description="The workspace’s language." value={data.language} shown={languages.find(([v]) => v === data.language)?.[1] ?? data.language} rules={z.string()} options={languages.map(([value, label]) => ({ value, label }))} onSave={editable('language')} />
          <ToggleRow title="Allow registration" description="Anyone can create an account, as a Viewer." checked={data.allowRegistration} disabled={!mayChange} onChange={(allowRegistration) => save({ allowRegistration })} />
          <ValueRow
            title="Automatic sign-out"
            description="Minutes without use before someone is signed out."
            value={String(data.sessionTimeoutMinutes)}
            shown={`${data.sessionTimeoutMinutes} minutes`}
            type="number"
            rules={z.string().refine((v) => /^\d+$/.test(v) && Number(v) >= 5 && Number(v) <= 1440, 'Enter 5 to 1440 minutes.')}
            onSave={mayChange ? (value) => save({ sessionTimeoutMinutes: Number(value) }) : undefined}
          />
        </>
      )}
    </SettingsPanel>
  )
}

export function ExportSection() {
  const [busy, setBusy] = useState(false)
  const download = async () => {
    setBusy(true)
    try {
      const data = await profileApi.export()
      const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }))
      const link = Object.assign(document.createElement('a'), { href: url, download: 'my-data.json' })
      link.click()
      // After the browser has taken the file.
      setTimeout(() => URL.revokeObjectURL(url), 10_000)
    } catch (error) {
      toast.error(messageOf(error))
    }
    setBusy(false)
  }
  return (
    <SettingsPanel title="Data export">
      <SettingRow title="Download my data" description="Your profile, job information, compensation, activity and preferences, as a JSON file.">
        <RowButton disabled={busy} onClick={() => void download()}>
          {busy ? <Spinner /> : <DownloadIcon />}
          Download
        </RowButton>
      </SettingRow>
    </SettingsPanel>
  )
}
