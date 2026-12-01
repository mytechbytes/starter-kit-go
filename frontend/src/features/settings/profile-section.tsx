import { useId } from 'react'
import { Link } from 'react-router-dom'

import { type Profile, profileApi } from '@/api'
import { ColumnsForm, SelectField, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { SettingsPanel } from '@/components/app/settings-layout'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { asForm, profileRules, timezones, useProfile, useProfileSaved } from '@/features/account/fields'
import { PictureEditor } from '@/features/account/picture'
import { countryOptions } from '@/features/auth/countries'
import { useLanguageOptions } from '@/features/language/model'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { tr, trx } from '@/lib/i18n'

// Widths in a grid of six: halves, thirds and the whole.
const half = 'sm:col-span-3'
const third = 'sm:col-span-3 lg:col-span-2'
const whole = 'sm:col-span-6'

/** Shown here, changed under Security, which asks for proof. */
function Fixed({ label, value, type }: { label: string; value: string; type: string }) {
  const id = useId()
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input id={id} type={type} value={value} readOnly className="bg-muted" />
      <FieldDescription>
        {trx('Change it under {link}.', { link: <Link to="/settings/security">{tr('Security')}</Link> })}
      </FieldDescription>
    </Field>
  )
}

function ProfileForm({ profile }: { profile: Profile }) {
  const saved = useProfileSaved()
  const languages = useLanguageOptions(profile.language)
  return (
    <ColumnsForm
      schema={profileRules(profile.fields)}
      defaultValues={asForm(profile)}
      onSubmit={async (values) => {
        await saved(await profileApi.save({ ...values, customFields: values.customFields as Record<string, string> }))
        toast.success(tr('Your profile is saved.'))
      }}
    >
      <div className={half}><TextField name="firstName" label={tr('First name')} autoComplete="given-name" /></div>
      <div className={half}><TextField name="lastName" label={tr('Last name')} autoComplete="family-name" /></div>
      <div className={whole}><TextField name="name" label={tr('Display name')} autoComplete="nickname" description={tr('How others see you.')} /></div>
      <div className={half}><Fixed label={tr('Email')} type="email" value={profile.user.email ?? ''} /></div>
      <div className={half}><Fixed label={tr('Mobile number')} type="tel" value={profile.user.phone ?? ''} /></div>
      <div className={half}><TextField name="jobTitle" label={tr('Job title')} autoComplete="organization-title" /></div>
      <div className={half}><TextField name="company" label={tr('Company')} autoComplete="organization" /></div>
      <div className={third}><SelectField name="country" label={tr('Country')} options={[{ value: '', label: tr('Not given') }, ...countryOptions()]} /></div>
      <div className={third}><SelectField name="timezone" label={tr('Time zone')} options={timezones(profile.timezone)} /></div>
      <div className={third}><SelectField name="language" label={tr('Language')} options={languages} /></div>
      <div className={whole}><TextField name="address" label={tr('Address')} autoComplete="street-address" /></div>
      <div className={third}><TextField name="city" label={tr('City')} autoComplete="address-level2" /></div>
      <div className={third}><TextField name="postcode" label={tr('Postcode')} autoComplete="postal-code" /></div>
      <div className={third}>
        <TextField name="dateOfBirth" label={tr('Date of birth')} type="date" autoComplete="bday" description={tr('Seen only by you and your administrators.')} />
      </div>
      {profile.fields.map((field) => (
        <div key={field.key} className={half}>
          {field.type === 'select' ? (
            <SelectField
              name={`customFields.${field.key}`}
              label={field.label}
              options={[...(field.required ? [] : [{ value: '', label: tr('Not given') }]), ...(field.options ?? []).map((o) => ({ value: o, label: o }))]}
            />
          ) : (
            <TextField name={`customFields.${field.key}`} label={field.label} type={field.type === 'date' ? 'date' : 'text'} inputMode={field.type === 'number' ? 'decimal' : undefined} />
          )}
        </div>
      ))}
    </ColumnsForm>
  )
}

export function ProfileSection() {
  const { data: profile, error, refetch } = useProfile()
  return (
    <SettingsPanel title={tr('My profile')} note={tr('Your own details and preferences. An administrator can change your role.')} plain>
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !profile ? (
        <Skeleton className="h-96" />
      ) : (
        <div className="grid gap-8">
          <PictureEditor profile={profile} />
          <ProfileForm profile={profile} />
        </div>
      )}
    </SettingsPanel>
  )
}
