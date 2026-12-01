import { useId } from 'react'
import { Link } from 'react-router-dom'

import { ColumnsForm, TextField } from '@/components/app/form'
import { Problem } from '@/components/app/page'
import { SettingsPanel } from '@/components/app/settings-layout'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { asText, detailForm, useProfile, useSaveProfile } from '@/features/account/fields'
import { messageOf } from '@/lib/format'

// Widths in a grid of six: halves, thirds and the whole.
const half = 'sm:col-span-3'
const third = 'sm:col-span-3 lg:col-span-2'
const whole = 'sm:col-span-6'

export function ProfileSection() {
  const { data: profile, error, refetch } = useProfile()
  const save = useSaveProfile()
  const emailId = useId()
  return (
    <SettingsPanel title="My profile" note="Your own details. An administrator can change your role." plain>
      {error ? (
        <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
      ) : !profile ? (
        <Skeleton className="h-96" />
      ) : (
        <ColumnsForm schema={detailForm} defaultValues={asText(profile)} onSubmit={(values) => save(profile, values)}>
          <div className={half}>
            <TextField name="name" label="Name" autoComplete="name" />
          </div>
          <div className={half}>
            {/* Shown here, changed under Security, which asks for the password. */}
            <Field>
              <FieldLabel htmlFor={emailId}>Email</FieldLabel>
              <Input id={emailId} type="email" value={profile.user.email} readOnly className="bg-muted" />
              <FieldDescription>
                Change it under <Link to="/settings/security">Security</Link>.
              </FieldDescription>
            </Field>
          </div>
          <div className={third}>
            <TextField name="jobTitle" label="Job title" autoComplete="organization-title" />
          </div>
          <div className={third}>
            <TextField name="phone" label="Phone" type="tel" autoComplete="tel" />
          </div>
          <div className={third}>
            <TextField name="dateOfBirth" label="Date of birth" type="date" autoComplete="bday" description="Seen only by you and your administrators." />
          </div>
          <div className={whole}>
            <TextField name="address" label="Address" autoComplete="street-address" />
          </div>
          <div className={half}>
            <TextField name="city" label="City" autoComplete="address-level2" />
          </div>
          <div className={half}>
            <TextField name="postcode" label="Postcode" autoComplete="postal-code" />
          </div>
        </ColumnsForm>
      )}
    </SettingsPanel>
  )
}
