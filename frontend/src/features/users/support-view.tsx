// Seeing the application as someone else does, to help them. Nothing can be changed while looking, the person is told,
// and it is recorded; the server is what sees to all three.
import { useState } from 'react'

import { type UserDetail, usersApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { page } from '@/components/app/crash'
import { FormDialog, TextAreaField } from '@/components/app/form'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

export function SupportView({ account }: { account: UserDetail }) {
  const allowed = useCan()(may.impersonate) && account.viewable
  const overview = useOverview()
  const [asking, setAsking] = useState(false)
  const { user } = account
  if (!allowed) return null
  return (
    <SettingsPanel title={tr('Support view')} note={tr('For finding out what someone sees. It ends after 30 minutes.')}>
      <SettingRow title={tr('View as this user')} description={tr('You see what they see and can change nothing. They are told, with your name and reason.')}>
        <Button variant="outline" onClick={() => setAsking(true)}>{tr('View as user')}</Button>
      </SettingRow>
      {overview.data && (
        <FormDialog
          open={asking}
          onOpenChange={setAsking}
          title={tr('View as {name}?', { name: user.name })}
          description={tr('Until you stop, this browser shows the application as they see it.')}
          submitLabel={msg('Start viewing')}
          schema={z.object({
            reason: z.string().trim().min(5, msg('Say why, in at least 5 characters.')).max(300, msg('Use at most 300 characters.')),
            currentPassword: proofRule(overview.data),
          })}
          defaultValues={{ reason: '', currentPassword: '' }}
          onSubmit={async (input) => {
            await usersApi.view(user.id, input)
            // Everything held so far is the viewer's own: the application starts afresh.
            page.go('/')
          }}
        >
          <TextAreaField name="reason" label={tr('Why')} rows={2} description={tr('The person reads this.')} />
          <ProofField overview={overview.data} />
        </FormDialog>
      )}
    </SettingsPanel>
  )
}
