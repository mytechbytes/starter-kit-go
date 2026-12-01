// The switch that stops changes while the application is worked on, and what people are told meanwhile.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PowerIcon, WrenchIcon } from 'lucide-react'
import { useState } from 'react'

import { confirm } from '@/components/app/confirm'
import { FormDialog, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useOfferedLanguages } from '@/features/language/model'
import { fromInput, messageOf, toInput, when } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type MaintenanceSwitch, maintenanceApi } from './api'
import { maintenanceKey } from './notice'

const rules = z.object({
  messages: z.record(z.string(), z.string().trim().max(500, msg('Use at most 500 characters.'))),
  expectedEnd: z.string(),
})

const key = [...maintenanceKey, 'switch']

export default function MaintenancePage() {
  const client = useQueryClient()
  const { data, error, refetch } = useQuery({ queryKey: key, queryFn: maintenanceApi.show })
  const languages = useOfferedLanguages().data?.languages ?? []
  /** What the dialog is for: switching on, or changing what is said while it is on. */
  const [writing, setWriting] = useState<'on' | 'change' | null>(null)

  const save = async (next: Parameters<typeof maintenanceApi.set>[0]) => {
    client.setQueryData<MaintenanceSwitch>(key, await maintenanceApi.set(next))
    await client.invalidateQueries({ queryKey: maintenanceKey })
  }

  const switchOff = async (state: MaintenanceSwitch) => {
    const sure = await confirm({ title: tr('Switch maintenance mode off?'), description: tr('Everyone can make changes again at once.'), action: tr('Switch off') })
    if (!sure) return
    try {
      await save({ enabled: false, messages: state.messages, expectedEnd: null })
      toast.success(tr('Maintenance mode is off.'))
    } catch (failure) {
      toast.error(messageOf(failure))
    }
  }

  return (
    <>
      <PageHeader title={tr('Maintenance')} description={tr('Stop changes while the application is worked on. People can still sign in and look.')} />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-48" />
      ) : (
        <Card>
          <CardContent>
            <SettingsPanel title={tr('Maintenance mode')} note={tr('While it is on, only those allowed to keep working can change anything. Scheduled work, such as billing, goes on.')}>
              <SettingRow
                title={data.enabled ? tr('Changes are refused') : tr('The application works normally')}
                tag={<Status tone={data.enabled ? 'warn' : 'plain'}>{data.enabled ? tr('On') : tr('Off')}</Status>}
                description={
                  data.enabled && data.startedAt
                    ? tr('Switched on {time} by {name}.', { time: when(data.startedAt), name: data.updatedBy || tr('a deleted account') })
                    : tr('Everyone sees a notice while it is on.')
                }
                value={data.enabled && data.expectedEnd ? <span className="text-xs text-muted-foreground">{tr('Expected to be over by {time}.', { time: when(data.expectedEnd) })}</span> : null}
              >
                {data.enabled ? (
                  <>
                    <Button variant="outline" onClick={() => setWriting('change')}><PencilIcon />{tr('Change the notice')}</Button>
                    <Button onClick={() => void switchOff(data)}><PowerIcon />{tr('Switch off')}</Button>
                  </>
                ) : (
                  <Button variant="destructive" onClick={() => setWriting('on')}><WrenchIcon />{tr('Switch on')}</Button>
                )}
              </SettingRow>
            </SettingsPanel>
          </CardContent>
        </Card>
      )}
      {data && (
        <FormDialog
          open={writing !== null}
          onOpenChange={(open) => !open && setWriting(null)}
          title={writing === 'on' ? tr('Switch maintenance mode on?') : tr('Change the notice')}
          description={writing === 'on' ? tr('Changes are refused at once, for everyone not allowed to keep working.') : undefined}
          submitLabel={writing === 'on' ? msg('Switch on') : msg('Save')}
          destructive={writing === 'on'}
          schema={rules}
          defaultValues={{
            messages: Object.fromEntries(languages.map((l) => [l.code, data.messages[l.code] ?? ''])),
            expectedEnd: toInput(data.expectedEnd),
          }}
          onSubmit={async (input) => {
            await save({ enabled: true, messages: input.messages, expectedEnd: fromInput(input.expectedEnd) })
            toast.success(writing === 'on' ? tr('Maintenance mode is on.') : tr('The notice is saved.'))
          }}
        >
          {languages.map((l) => (
            <TextAreaField
              key={l.code}
              name={`messages.${l.code}`}
              label={tr('Notice in {language}', { language: l.nativeName })}
              lang={l.code}
              rows={2}
              description={l.code === 'en' ? tr('Left empty, the application says that it is being maintained.') : undefined}
            />
          ))}
          <TextField name="expectedEnd" type="datetime-local" label={tr('Expected to be over')} description={tr('In this device’s time. It does not switch itself off.')} />
        </FormDialog>
      )}
    </>
  )
}
