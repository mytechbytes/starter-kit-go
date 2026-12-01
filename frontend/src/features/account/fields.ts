// One's own profile: reading it, the rules of its form, and saving it. Used by the profile and by the settings.
import { useQuery, useQueryClient } from '@tanstack/react-query'

import { type Profile, type ProfileField, type ProfileInput, profileApi } from '@/api'
import { useSetSessionUser } from '@/auth/session'
import { z } from '@/lib/zod'
import { msg, tr } from '@/lib/i18n'

export const profileKey = ['profile']

export const useProfile = () => useQuery({ queryKey: profileKey, queryFn: profileApi.get })

export const timezones = (current: string) =>
  [...new Set(['UTC', ...Intl.supportedValuesOf('timeZone'), current])].map((zone) => ({ value: zone, label: zone.replaceAll('_', ' ') }))

const text = (most: number) => z.string().trim().max(most, { error: () => tr('Use at most {most} characters.', { most }) })
const date = z.union([z.literal(''), z.iso.date(msg('Enter a date.'))])

function customRule(field: ProfileField) {
  const needed = tr('Fill in {value}.', { value: field.label.toLowerCase() })
  const base =
    field.type === 'number'
      ? z.string().trim().refine((v) => v === '' || !Number.isNaN(Number(v)), msg('Enter a number.'))
      : field.type === 'date'
        ? date
        : text(200)
  return field.required ? base.refine((v) => v !== '', needed) : base
}

export const profileRules = (fields: ProfileField[]) =>
  z.object({
    firstName: text(80),
    lastName: text(80),
    name: text(80).min(1, msg('Enter a display name.')),
    jobTitle: text(80),
    company: text(80),
    timezone: z.string().min(1, msg('Choose a time zone.')),
    language: z.string().min(1, msg('Choose a language.')),
    country: z.string(),
    address: text(200),
    city: text(80),
    postcode: text(20),
    dateOfBirth: date,
    customFields: z.object(Object.fromEntries(fields.map((f) => [f.key, customRule(f)]))),
  })

/** The profile as the form's inputs hold it. */
export const asForm = (p: Profile): ProfileInput => ({
  firstName: p.firstName,
  lastName: p.lastName,
  name: p.user.name,
  jobTitle: p.user.jobTitle ?? '',
  company: p.company ?? '',
  timezone: p.timezone,
  language: p.language,
  country: p.country ?? '',
  address: p.address ?? '',
  city: p.city ?? '',
  postcode: p.postcode ?? '',
  dateOfBirth: p.dateOfBirth ?? '',
  // Only the fields that exist now: a value kept for one that was removed would be refused.
  customFields: Object.fromEntries(p.fields.map((f) => [f.key, p.customFields[f.key] ?? ''])),
})

/** Takes a changed profile into the screens, the top bar included. */
export function useProfileSaved() {
  const client = useQueryClient()
  const setUser = useSetSessionUser()
  return async (saved: Profile) => {
    client.setQueryData(profileKey, saved)
    setUser(saved.user, { timezone: saved.timezone, language: saved.language })
    await client.invalidateQueries({ queryKey: [...profileKey, 'activity'] })
    await client.invalidateQueries({ queryKey: ['users'] })
  }
}
