// Switching parts of the application on and off. The built-in ones are checked by the server itself; those added here are
// for new code, or another application, to ask about.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PencilIcon, PlusIcon, Trash2Icon, UsersRoundIcon } from 'lucide-react'
import { useState } from 'react'
import { useWatch } from 'react-hook-form'

import { type FeatureFlag, featuresApi } from '@/api'
import { featuresKey } from '@/auth/features'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { confirm } from '@/components/app/confirm'
import { ChecksField, FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { PageHeader, Problem, Status } from '@/components/app/page'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Switch } from '@/components/ui/switch'
import { bigSwitch } from '@/features/settings/edit-value'
import { useSayWhenItFails } from '@/features/teams/model'
import { count, messageOf, onDay } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

const words = {
  name: z.string().trim().min(1, msg('Enter a name.')).max(80, msg('Use at most 80 characters.')),
  description: z.string().trim().max(300, msg('Use at most 300 characters.')),
}
const newRules = z.object({
  key: z.string().trim().regex(/^[a-z][a-z0-9_.-]{1,59}$/, msg('Use 2 to 60 small letters, digits, dots, dashes or underscores, starting with a letter.')),
  ...words,
})

/** The program's own features are said in the reader's language; an added flag keeps the words it was given. */
const named = (flag: FeatureFlag) => (flag.builtIn ? tr(flag.name) : flag.name)
const described = (flag: FeatureFlag) => (flag.builtIn ? tr(flag.description) : flag.description)

/** Who an added flag is on for, in a few words. */
function audienceOf(flag: FeatureFlag) {
  if (!flag.targeted) return ''
  const parts = [
    flag.teamIds.length > 0 && count(flag.teamIds.length, 'team'),
    flag.planIds.length > 0 && count(flag.planIds.length, 'plan'),
    flag.percent > 0 && tr('{percent}% of teams', { percent: flag.percent }),
  ].filter(Boolean)
  return parts.length ? tr('For {who}', { who: parts.join(', ') }) : tr('For no team yet')
}

const audienceRules = z.object({
  who: z.enum(['everyone', 'some']),
  teamIds: z.array(z.string()),
  planIds: z.array(z.string()),
  percent: z.string().trim().refine((v) => v === '' || (/^\d{1,3}$/.test(v) && Number(v) <= 100), msg('Choose from 0 to 100 percent.')),
})

/** The choices that make sense only for some teams. A team or plan chosen before and not listed now stays chosen. */
function SomeTeams({ flag, targets }: { flag: FeatureFlag; targets: { plans: { id: string; name: string }[]; teams: { id: string; name: string }[] } }) {
  const who = useWatch({ name: 'who' })
  if (who !== 'some') return null
  const options = (listed: { id: string; name: string }[], chosen: string[]) => [
    ...listed.map((c) => ({ value: c.id, label: c.name })),
    ...chosen.filter((id) => !listed.some((c) => c.id === id)).map((id) => ({ value: id, label: id })),
  ]
  return (
    <>
      <TextField name="percent" label={tr('Share of all teams (%)')} inputMode="numeric" autoComplete="off" description={tr('Besides those chosen below. A team that has it keeps it as the share grows.')} />
      <ChecksField name="teamIds" label={tr('Teams')} options={options(targets.teams, flag.teamIds)} />
      <ChecksField name="planIds" label={tr('Teams on these plans')} options={options(targets.plans, flag.planIds)} />
    </>
  )
}

function Audience({ flag, onOpenChange, onChanged }: { flag: FeatureFlag | null; onOpenChange: (open: boolean) => void; onChanged: () => Promise<unknown> }) {
  const targets = useQuery({ queryKey: [...featuresKey, 'targets'], queryFn: () => featuresApi.targets(''), enabled: flag !== null })
  useSayWhenItFails(flag !== null, targets.error)
  return (
    <FormDialog
      open={flag !== null && targets.data !== undefined}
      onOpenChange={onOpenChange}
      title={tr('Who gets {name}', { name: flag?.name ?? '' })}
      description={tr('While it is switched on.')}
      schema={audienceRules}
      defaultValues={{
        who: flag?.targeted ? ('some' as const) : ('everyone' as const), teamIds: flag?.teamIds ?? [], planIds: flag?.planIds ?? [],
        percent: flag?.percent ? String(flag.percent) : '',
      }}
      onSubmit={async (input) => {
        await featuresApi.change(flag!.key, {
          audience: { targeted: input.who === 'some', teamIds: input.teamIds, planIds: input.planIds, percent: Number(input.percent || 0) },
        })
        toast.success(tr('The flag is saved.'))
        await onChanged()
      }}
    >
      <SelectField name="who" label={tr('On for')} options={[{ value: 'everyone', label: msg('Everyone') }, { value: 'some', label: msg('Some teams') }]} />
      {flag && targets.data && <SomeTeams flag={flag} targets={targets.data} />}
    </FormDialog>
  )
}

function Row({ flag, onEdit, onAim, onChanged }: { flag: FeatureFlag; onEdit: () => void; onAim: () => void; onChanged: () => Promise<unknown> }) {
  const mayChange = useCan()(may.updateFeatures)
  // What was just chosen shows while it is saved; a refusal puts it back.
  const [saving, setSaving] = useState<boolean | null>(null)
  const name = named(flag)

  const choose = async (enabled: boolean) => {
    // Switching a built-in feature off takes it from everyone at once.
    if (!enabled && flag.builtIn) {
      const sure = await confirm({ title: tr('Switch off {name}?', { name }), description: described(flag), action: tr('Switch off'), destructive: true })
      if (!sure) return
    }
    setSaving(enabled)
    try {
      await featuresApi.change(flag.key, { enabled })
      toast.success(tr(enabled ? msg('{name} is on.') : msg('{name} is off.'), { name }))
      await onChanged()
    } catch (error) {
      toast.error(messageOf(error))
    }
    setSaving(null)
  }

  const remove = async () => {
    const sure = await confirm({ title: tr('Delete {name}?', { name }), description: tr('Code that asks about it will be told it is off.'), action: tr('Delete'), destructive: true })
    if (!sure) return
    try {
      await featuresApi.remove(flag.key)
      toast.success(tr('Deleted {name}.', { name }))
    } catch (error) {
      toast.error(messageOf(error))
    }
    await onChanged()
  }

  return (
    <SettingRow
      title={name}
      tag={<Status tone={flag.enabled ? 'good' : 'plain'}>{flag.enabled ? tr('On') : tr('Off')}</Status>}
      description={[described(flag) || tr('No description.'), audienceOf(flag)].filter(Boolean).join(' · ')}
      value={
        <span className="grid justify-items-end gap-0.5 text-xs text-muted-foreground">
          <code>{flag.key}</code>
          {flag.updatedAt && <span>{tr('Changed {day} by {name}', { day: onDay(flag.updatedAt), name: flag.updatedBy || tr('a deleted account') })}</span>}
        </span>
      }
    >
      {mayChange && !flag.builtIn && (
        <>
          <Button variant="outline" size="icon" aria-label={tr('Choose who gets {name}', { name })} onClick={onAim}><UsersRoundIcon /></Button>
          <Button variant="outline" size="icon" aria-label={tr('Rename {name}', { name })} onClick={onEdit}><PencilIcon /></Button>
          <Button variant="ghost" size="icon" aria-label={tr('Delete {name}', { name })} onClick={() => void remove()}><Trash2Icon /></Button>
        </>
      )}
      <Switch aria-label={name} className={bigSwitch} checked={saving ?? flag.enabled} disabled={!mayChange || saving !== null} onCheckedChange={(on) => void choose(on)} />
    </SettingRow>
  )
}

export default function FeaturesPage() {
  const client = useQueryClient()
  const mayChange = useCan()(may.updateFeatures)
  const { data, error, refetch } = useQuery({ queryKey: [...featuresKey, 'all'], queryFn: featuresApi.all })
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<FeatureFlag | null>(null)
  const [aiming, setAiming] = useState<FeatureFlag | null>(null)
  /** A switch changes the menu, the sign-in screen and more, so everything is asked for again. */
  const changed = () => client.invalidateQueries()

  const panel = (title: string, note: string, flags: FeatureFlag[], empty?: string) => (
    <Card>
      <CardContent>
        <SettingsPanel title={title} note={note}>
          {flags.length === 0 && <p className="py-5 text-muted-foreground">{empty}</p>}
          {flags.map((flag) => <Row key={flag.key} flag={flag} onEdit={() => setEditing(flag)} onAim={() => setAiming(flag)} onChanged={changed} />)}
        </SettingsPanel>
      </CardContent>
    </Card>
  )

  return (
    <>
      <PageHeader
        title={tr('Feature flags')}
        description={tr('Switch parts of the application on and off, for everyone or for some teams.')}
        actions={mayChange && <Button onClick={() => setAdding(true)}><PlusIcon />{tr('Add flag')}</Button>}
      />
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !data ? (
        <Skeleton className="h-96" />
      ) : (
        <>
          {!mayChange && <p className="text-muted-foreground">{tr('You can look at these flags, not switch them.')}</p>}
          {panel(tr('Built into the application'), tr('While one is off, its screens are hidden and the server refuses it.'), data.filter((f) => f.builtIn))}
          {panel(tr('Added flags'), tr('For new features and other applications to ask about, by their key. Anyone can see which keys exist.'), data.filter((f) => !f.builtIn), tr('No flags added yet.'))}
        </>
      )}
      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title={tr('Add flag')}
        description={tr('It starts switched off.')}
        submitLabel={tr('Add')}
        schema={newRules}
        defaultValues={{ key: '', name: '', description: '' }}
        onSubmit={async (input) => {
          await featuresApi.add(input)
          toast.success(tr('Added {name}.', { name: input.name }))
          await changed()
        }}
      >
        <TextField name="key" label={tr('Key')} description={tr('What code asks for, such as checkout.new_flow. It cannot be changed.')} autoComplete="off" />
        <TextField name="name" label={tr('Name')} autoComplete="off" />
        <TextAreaField name="description" label={tr('Description')} rows={3} />
      </FormDialog>
      <Audience key={aiming?.key ?? 'none'} flag={aiming} onOpenChange={(open) => !open && setAiming(null)} onChanged={changed} />
      <FormDialog
        open={editing !== null}
        onOpenChange={(open) => !open && setEditing(null)}
        title={tr('Rename {name}', { name: editing?.name ?? '' })}
        description={editing?.key}
        schema={z.object(words)}
        defaultValues={{ name: editing?.name ?? '', description: editing?.description ?? '' }}
        onSubmit={async (input) => {
          await featuresApi.change(editing!.key, input)
          toast.success(tr('The flag is saved.'))
          await changed()
        }}
      >
        <TextField name="name" label={tr('Name')} autoComplete="off" />
        <TextAreaField name="description" label={tr('Description')} rows={3} />
      </FormDialog>
    </>
  )
}
