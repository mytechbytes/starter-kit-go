// One message: its wording, what may go into it, and how it looks filled in.
import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useFormContext } from 'react-hook-form'
import { useParams } from 'react-router-dom'

import { type MessageTemplate, templatesApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { confirm } from '@/components/app/confirm'
import { ColumnsForm, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { channelNames } from '@/features/notifications/model'
import { TemplateLanguage, templatesKey, useTemplateLanguage, useTemplates } from '@/features/notifications/templates-page'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const rules = z.object({ subject: z.string(), body: z.string().trim().min(1, msg('Enter the message.')) })

/** Shows the wording as typed, filled with examples. The server fills it, so that it looks as it will be sent. */
function Preview({ template }: { template: MessageTemplate }) {
  const { getValues, setError, clearErrors } = useFormContext<{ subject: string; body: string }>()
  const [shown, setShown] = useState<{ subject: string; body: string } | null>(null)
  return (
    <div className="grid gap-3 sm:col-span-6">
      <Button
        type="button"
        variant="outline"
        className="justify-self-start"
        onClick={async () => {
          clearErrors()
          try {
            setShown(await templatesApi.preview(template.event, template.channel, getValues()))
          } catch (error) {
            setShown(null)
            const fields = error instanceof Error && 'fields' in error ? (error.fields as Record<string, string>) : {}
            for (const name of ['subject', 'body'] as const) if (fields[name]) setError(name, { message: fields[name] })
            if (!fields.subject && !fields.body) toast.error(messageOf(error))
          }
        }}
      >{tr('Preview')}</Button>
      {shown && (
        <section aria-label={tr('Preview')} className="grid gap-2 rounded-lg border bg-muted/40 p-4">
          {shown.subject && <p className="font-semibold break-words">{shown.subject}</p>}
          <p className="break-words whitespace-pre-wrap">{shown.body}</p>
        </section>
      )}
    </div>
  )
}

function Template({ template }: { template: MessageTemplate }) {
  const client = useQueryClient()
  const mayChange = useCan()(may.updateTemplates)
  /** Keeps what a change answered in the list. */
  const saved = (next: MessageTemplate) =>
    client.setQueryData<MessageTemplate[]>(templatesKey(next.language), (all) =>
      all?.map((t) => (t.event === next.event && t.channel === next.channel ? next : t)),
    )
  const restore = async () => {
    const sure = await confirm({ title: tr('Use the built-in wording?'), description: tr('Your wording of this message is thrown away.'), action: tr('Use built-in'), destructive: true })
    if (!sure) return
    try {
      saved(await templatesApi.reset(template.event, template.channel, template.language))
      toast.success(tr('The built-in wording is in use.'))
    } catch (error) {
      toast.error(messageOf(error))
    }
  }
  return (
    <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
      <Card>
        <CardContent className="grid gap-4">
          {!mayChange && <p className="text-muted-foreground">{tr('You can look at this wording, not change it.')}</p>}
          <ColumnsForm
            // The form starts again when the wording in use changes.
            key={JSON.stringify([template.subject, template.body])}
            schema={rules}
            defaultValues={{ subject: template.subject, body: template.body }}
            onSubmit={async (input) => {
              saved(await templatesApi.save(template.event, template.channel, template.language, input))
              toast.success(tr('The wording is saved.'))
            }}
          >
            {template.channel !== 'sms' && (
              <div className="sm:col-span-6">
                <TextField name="subject" label={template.channel === 'email' ? tr('Subject') : tr('Title')} readOnly={!mayChange} />
              </div>
            )}
            <div className="sm:col-span-6">
              <TextAreaField name="body" label={tr('Message')} rows={template.channel === 'email' ? 12 : 4} readOnly={!mayChange} />
            </div>
            {mayChange && <Preview template={template} />}
          </ColumnsForm>
          {mayChange && template.changed && (
            <Button variant="ghost" className="justify-self-start text-destructive" onClick={() => void restore()}>{tr('Use built-in wording')}</Button>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardContent className="grid gap-3">
          <h2 className="text-base font-semibold">{tr('What you can put in')}</h2>
          <p className="text-muted-foreground">{tr('Write a placeholder exactly as shown. It is replaced when the message is sent.')}</p>
          <dl className="grid gap-3">
            {template.variables.map((v) => (
              <div key={v.name} className="min-w-0">
                <dt className="flex flex-wrap items-center gap-2">
                  <code className="text-sm">{`{{.${v.name}}}`}</code>
                  {template.required.includes(v.name) && <Status tone="warn">{tr('Required')}</Status>}
                </dt>
                <dd className="break-words text-muted-foreground">{tr('For example: {example}', { example: v.example })}</dd>
              </div>
            ))}
          </dl>
        </CardContent>
      </Card>
    </div>
  )
}

export default function TemplatePage() {
  const { event, channel } = useParams()
  const { language, query } = useTemplateLanguage()
  const { data, error, refetch } = useTemplates(language)
  const template = data?.find((t) => t.event === event && t.channel === channel)
  const back = { to: `/admin/templates${query}`, label: tr('Message templates') }
  return (
    <>
      <PageHeader
        title={template ? tr(template.name) : tr('Message template')}
        description={template && tr(channelNames[template.channel])}
        back={back}
        actions={
          <>
            {template?.changed && <Status tone="info">{tr('Changed')}</Status>}
            <TemplateLanguage />
          </>
        }
      />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-96" />
      ) : !template ? (
        <p>{tr('There is no such message.')}</p>
      ) : (
        <Template key={`${event} ${channel} ${language}`} template={template} />
      )}
    </>
  )
}
