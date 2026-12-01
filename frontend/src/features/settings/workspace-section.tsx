// Settings → Workspace: how this installation works, for everyone. Each change saves the settings whole.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { useState } from 'react'

import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { type ProfileField, type Role, type Settings, rolesApi, settingsApi } from '@/api'
import { confirm } from '@/components/app/confirm'
import { CheckboxField, FormDialog, SelectField, TextAreaField, TextField } from '@/components/app/form'
import { Problem, Status } from '@/components/app/page'
import type { Option } from '@/components/app/select-one'
import { SettingRow, SettingsPanel } from '@/components/app/settings-layout'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import { DataError } from '@/data/source'
import { timezones } from '@/features/account/fields'
import { useLanguageOptions } from '@/features/language/model'
import { RowButton, ValueRow, bigSwitch } from '@/features/settings/edit-value'
import { count, messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

export const settingsKey = ['settings']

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
      {saving !== null && <Spinner />}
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

const requirable = [
  ['lastName', msg('Last name')],
  ['email', msg('Email, when joining without one')],
  ['company', msg('Company')],
  ['jobTitle', msg('Job title')],
  ['country', msg('Country')],
] as const

const fieldTypes = { text: msg('Text'), number: msg('Number'), date: msg('Date'), select: msg('A choice') } as const

const fieldRules = z
  .object({
    label: z.string().trim().min(1, msg('Enter a label.')).max(60, msg('Use at most 60 characters.')),
    key: z.string().trim().regex(/^[a-z][A-Za-z0-9_]{0,39}$/, msg('A small letter, then letters, numbers or underscores.')),
    type: z.enum(['text', 'number', 'date', 'select']),
    options: z.string(),
    required: z.boolean(),
  })
  .refine((f) => f.type !== 'select' || f.options.trim() !== '', { path: ['options'], message: msg('Add at least one choice.') })

/** Adds a profile field, or changes the one at `index`. */
function FieldDialog({ fields, index, open, onOpenChange, save }: {
  fields: ProfileField[]
  index: number
  open: boolean
  onOpenChange: (open: boolean) => void
  save: (fields: ProfileField[]) => Promise<unknown>
}) {
  const field = fields[index]
  return (
    <FormDialog
      open={open}
      onOpenChange={onOpenChange}
      title={field ? tr('Change {label}', { label: field.label }) : tr('Add profile field')}
      description={tr('People fill it in under their profile.')}
      submitLabel={field ? tr('Save') : tr('Add field')}
      schema={fieldRules}
      defaultValues={{
        label: field?.label ?? '',
        key: field?.key ?? '',
        type: field?.type ?? ('text' as const),
        options: field?.options?.join('\n') ?? '',
        required: field?.required ?? false,
      }}
      onSubmit={async (input) => {
        if (fields.some((f, i) => i !== index && f.key === input.key)) {
          throw new DataError(tr('Another field has this key.'), { key: msg('Another field has this key.') }, 422)
        }
        const made: ProfileField = {
          key: input.key,
          label: input.label,
          type: input.type,
          required: input.required,
          ...(input.type === 'select' ? { options: input.options.split('\n').map((o) => o.trim()).filter(Boolean) } : {}),
        }
        const next = field ? fields.map((f, i) => (i === index ? made : f)) : [...fields, made]
        try {
          await save(next)
        } catch (error) {
          // The server names the field by its place; the dialog holds one.
          if (error instanceof DataError) {
            const at = `profileFields.${field ? index : fields.length}.`
            const mine = Object.entries(error.fields).filter(([name]) => name.startsWith(at)).map(([name, m]) => [name.slice(at.length), m])
            if (mine.length) throw new DataError(error.message, Object.fromEntries(mine), error.status)
          }
          throw error
        }
      }}
    >
      <TextField name="label" label={tr('Label')} autoComplete="off" />
      <TextField name="key" label={tr('Key')} autoComplete="off" readOnly={field !== undefined} description={tr('Names the value for programs. It cannot change.')} />
      <SelectField name="type" label={tr('Holds')} options={Object.entries(fieldTypes).map(([value, label]) => ({ value, label }))} />
      <TextAreaField name="options" label={tr('Choices')} description={tr('For a choice: one on each line.')} rows={3} />
      <CheckboxField name="required" label={tr('Must be filled in')} />
    </FormDialog>
  )
}

const text = (most: number, needed: string) => z.string().trim().min(1, needed).max(most, { error: () => tr('Use at most {most} characters.', { most }) })

function Loaded({ data, roles }: { data: Settings; roles: Role[] | undefined }) {
  const languages = useLanguageOptions()
  const client = useQueryClient()
  const mayChange = useCan()(may.updateSettings)
  const [editing, setEditing] = useState(-1)
  const [open, setOpen] = useState(false)

  const save = async (patch: Partial<Settings>) => {
    client.setQueryData(settingsKey, await settingsApi.save({ ...data, ...patch }))
    await client.invalidateQueries({ queryKey: ['auth-config'] })
    toast.success(tr('Settings saved.'))
  }
  /** Saves one value from its dialog, showing the server's refusal at the input there. */
  const editable = <K extends keyof Settings>(field: K, as: (value: string) => Settings[K] = (v) => v as Settings[K]) =>
    mayChange
      ? async (value: string) => {
          try {
            await save({ [field]: as(value) })
          } catch (error) {
            if (error instanceof DataError && error.fields[field]) {
              throw new DataError(error.message, { value: error.fields[field] }, error.status)
            }
            throw error
          }
        }
      : undefined

  const named = (id: string) => roles?.find((r) => r.id === id)?.name ?? ''
  const choices = (fits: (r: Role) => boolean): Option[] => (roles ?? []).filter(fits).map((r) => ({ value: r.id, label: r.name }))
  const roleRow = (title: string, description: string, field: 'defaultPlatformRoleId' | 'defaultTeamRoleId' | 'formerOwnerRoleId', options: Option[]) => (
    <ValueRow
      title={title}
      description={description}
      value={data[field]}
      shown={tr(named(data[field]) || '—')}
      rules={z.string().min(1, msg('Choose a role.'))}
      options={options}
      onSave={roles ? editable(field) : undefined}
    />
  )
  const teamRole = (r: Role) => r.scope === 'team' && !r.locked

  return (
    <div className="grid gap-8">
      <SettingsPanel title={tr('Workspace')} note={mayChange ? tr('How this workspace works, for everyone.') : tr('You can look at these settings, not change them.')}>
        <ValueRow title={tr('Workspace name')} description={tr('Shown to everyone here, and in messages.')} value={data.workspaceName} rules={text(80, msg('Enter a name.'))} onSave={editable('workspaceName')} />
        <ValueRow title={tr('Support email')} description={tr('Where people write for help.')} value={data.supportEmail} type="email" rules={z.email(msg('Enter a valid email address.'))} onSave={editable('supportEmail')} />
        <ValueRow title={tr('Time zone')} description={tr('What a new account starts with.')} value={data.timezone} rules={z.string()} options={timezones(data.timezone)} onSave={editable('timezone')} />
        <ValueRow title={tr('Language')} description={tr('What a new account starts with.')} value={data.language} shown={languages.find((l) => l.value === data.language)?.label ?? data.language} rules={z.string()} options={languages} onSave={editable('language')} />
      </SettingsPanel>

      <SettingsPanel title={tr('Joining')}>
        <ToggleRow title={tr('Allow registration')} description={tr('Anyone can create an account. People you add are invited either way.')} checked={data.allowRegistration} disabled={!mayChange} onChange={(allowRegistration) => save({ allowRegistration })} />
        <ToggleRow title={tr('Confirm email addresses')} description={tr('A new account confirms its address before first signing in.')} checked={data.requireEmailVerification} disabled={!mayChange} onChange={(requireEmailVerification) => save({ requireEmailVerification })} />
        <ToggleRow title={tr('Personal team')} description={tr('Each new person gets a team of their own.')} checked={data.createPersonalTeam} disabled={!mayChange} onChange={(createPersonalTeam) => save({ createPersonalTeam })} />
        {requirable.map(([field, label]) => (
          <ToggleRow
            key={field}
            title={tr('Require: {label}', { label: tr(label) })}
            description={tr('Asked of everyone who registers.')}
            checked={data.requiredFields.includes(field)}
            disabled={!mayChange}
            onChange={(on) => save({ requiredFields: on ? [...data.requiredFields, field] : data.requiredFields.filter((f) => f !== field) })}
          />
        ))}
        {roleRow(tr('Role for new accounts'), tr('It can hold nothing on the platform.'), 'defaultPlatformRoleId', choices((r) => r.scope === 'platform' && !r.locked && !r.permissions.some((p) => p.startsWith('platform:'))))}
      </SettingsPanel>

      <SettingsPanel title={tr('Teams')}>
        <ValueRow
          title={tr('Adding members directly')}
          description={tr('Who can be added to a team without being invited.')}
          value={data.teamDirectAdd}
          shown={data.teamDirectAdd === 'any' ? tr('Anyone with an account') : tr('Only people already shared a team with')}
          rules={z.string()}
          options={[{ value: 'known', label: tr('Only people already shared a team with') }, { value: 'any', label: tr('Anyone with an account') }]}
          onSave={editable('teamDirectAdd')}
        />
        {roleRow(tr('Role for new members'), tr('Offered when inviting, unless a team chooses another.'), 'defaultTeamRoleId', choices(teamRole))}
        {roleRow(tr('Role of a former owner'), tr('What an owner holds after handing a team on.'), 'formerOwnerRoleId', choices(teamRole))}
      </SettingsPanel>

      <SettingsPanel title={tr('Sign-in and terms')}>
        <ValueRow
          title={tr('Automatic sign-out')}
          description={tr('Minutes without use before someone is signed out.')}
          value={String(data.sessionTimeoutMinutes)}
          shown={count(data.sessionTimeoutMinutes, 'minute')}
          type="number"
          rules={z.string().refine((v) => /^\d+$/.test(v) && Number(v) >= 5 && Number(v) <= 1440, msg('Enter 5 to 1440 minutes.'))}
          onSave={editable('sessionTimeoutMinutes', Number)}
        />
        <ValueRow title={tr('Terms version')} description={tr('Recorded when someone accepts the terms.')} value={data.termsVersion} rules={text(20, msg('Enter a version.'))} onSave={editable('termsVersion')} />
        <ValueRow title={tr('Privacy policy version')} description={tr('Recorded when someone accepts the policy.')} value={data.privacyVersion} rules={text(20, msg('Enter a version.'))} onSave={editable('privacyVersion')} />
      </SettingsPanel>

      <SettingsPanel title={tr('Profile fields')} note={tr('Further things asked in everyone’s profile.')}>
        {data.profileFields.length === 0 && <p className="py-5 text-muted-foreground">{tr('No further fields.')}</p>}
        {data.profileFields.map((f, index) => (
          <SettingRow
            key={f.key}
            title={f.label}
            description={f.type === 'select' ? `${tr(fieldTypes[f.type])}: ${f.options?.join(', ')}` : tr(fieldTypes[f.type])}
            tag={f.required ? <Status tone="warn">{tr('Required')}</Status> : undefined}
          >
            {mayChange && (
              <>
                <RowButton aria-label={tr('Edit {label}', { label: f.label })} onClick={() => { setEditing(index); setOpen(true) }}>{tr('Edit')}</RowButton>
                <Button
                  variant="ghost"
                  aria-label={tr('Remove {label}', { label: f.label })}
                  onClick={async () => {
                    if (!(await confirm({ title: tr('Remove {label}?', { label: f.label }), description: tr('It is no longer asked or shown. What people wrote is kept.'), action: tr('Remove'), destructive: true }))) return
                    try {
                      await save({ profileFields: data.profileFields.filter((_, i) => i !== index) })
                    } catch (error) {
                      toast.error(messageOf(error))
                    }
                  }}
                >{tr('Remove')}</Button>
              </>
            )}
          </SettingRow>
        ))}
        {mayChange && (
          <div className="py-4">
            <Button variant="outline" onClick={() => { setEditing(-1); setOpen(true) }}>
              <PlusIcon />{tr('Add field')}</Button>
          </div>
        )}
      </SettingsPanel>
      <FieldDialog key={editing} fields={data.profileFields} index={editing} open={open} onOpenChange={setOpen} save={(profileFields) => save({ profileFields })} />
    </div>
  )
}

export function WorkspaceSection() {
  const can = useCan()
  const { data, error, refetch } = useQuery({ queryKey: settingsKey, queryFn: settingsApi.get })
  const mayList = can(may.viewRoles)
  const roles = useQuery({ queryKey: ['roles', 'all', ''], queryFn: () => rolesApi.all(), enabled: mayList })
  const problem = error ?? roles.error
  if (problem) return <Problem retry={() => { void refetch(); void roles.refetch() }}>{messageOf(problem)}</Problem>
  if (!data || (mayList && !roles.data)) return <Skeleton className="h-96" />
  return <Loaded data={data} roles={roles.data} />
}
