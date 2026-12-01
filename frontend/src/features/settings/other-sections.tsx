// Settings → Data export: a copy of one's own data.
import { DownloadIcon } from 'lucide-react'
import { useState } from 'react'

import { profileApi } from '@/api'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Spinner } from '@/components/ui/spinner'
import { RowButton } from '@/features/settings/edit-value'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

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
    <SettingsPanel title={tr('Data export')}>
      <SettingRow title={tr('Download my data')} description={tr('Your profile, sign-in methods, sessions, history and teams, as a JSON file.')}>
        <RowButton disabled={busy} onClick={() => void download()}>
          {busy ? <Spinner /> : <DownloadIcon />}
          {tr('Download')}
        </RowButton>
      </SettingRow>
    </SettingsPanel>
  )
}
