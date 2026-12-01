// Where a team's webhook leads and what it is told: the same questions to add one and to change one.
import { type SecurityOverview, type TeamDetail } from '@/api'
import { ChecksField, FormDialog, TextField } from '@/components/app/form'
import { useOverview } from '@/features/security/overview'
import { ProofField, proofRule } from '@/features/security/proof'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

import { type Webhook, webhooksApi } from './api'
import { eventName } from './model'

const rules = (overview: SecurityOverview) =>
  z.object({
    url: z.string().trim().min(1, msg('Enter an address.')).max(1000, msg('That is too long.')),
    description: z.string().trim().max(200, msg('Use at most 200 characters.')),
    events: z.array(z.string()).min(1, msg('Choose at least one event.')),
    currentPassword: proofRule(overview),
  })

/** Adds a webhook, or changes `hook`. `offered` are the events the one asking may choose. */
export function WebhookDialog({ team, hook, offered, open, onOpenChange, onSaved }: {
  team: TeamDetail
  hook?: Webhook
  offered: string[]
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Told the signing secret, for one just added. */
  onSaved: (secret?: string) => unknown
}) {
  const overview = useOverview()
  if (!overview.data) return null
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={hook ? tr('Edit webhook') : tr('Add webhook')}
      description={tr('We send a signed message to your address when something you tick happens in {name}.', { name: team.name })}
      submitLabel={hook ? tr('Save') : tr('Add')}
      schema={rules(overview.data)}
      defaultValues={{
        url: hook?.url ?? '',
        description: hook?.description ?? '',
        events: hook?.events.filter((e) => offered.includes(e)) ?? [],
        currentPassword: '',
      }}
      onSubmit={async (input) => {
        if (hook) {
          await webhooksApi.save(team.id, hook.id, input)
          toast.success(tr('The webhook is saved.'))
          await onSaved()
        } else {
          const made = await webhooksApi.create(team.id, input)
          // The next dialog opens once this one has closed.
          setTimeout(() => void onSaved(made.secret))
        }
      }}
    >
      <TextField name="url" label={tr('Address')} description={tr('An https address on the public internet.')} type="url" inputMode="url" autoComplete="off" />
      <TextField name="description" label={tr('Description')} autoComplete="off" />
      <ChecksField name="events" label={tr('Events')} options={offered.map((event) => ({ value: event, label: eventName(event), note: event }))} />
      <ProofField overview={overview.data} />
    </FormDialog>
  )
}
