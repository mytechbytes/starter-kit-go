// The personal details a person may change, each with its rules. Used by the profile and by the settings.
import { useQuery, useQueryClient } from '@tanstack/react-query'

import { type Profile, type ProfileInput, profileApi } from '@/api'
import { sessionKey, useSession } from '@/auth/session'
import { toast } from '@/lib/toast'
import { z } from '@/lib/zod'

export const profileKey = ['profile']

const short = z.string().trim().max(80, 'Use at most 80 characters.')

export const detailRules = {
  name: short.min(1, 'Enter your name.'),
  jobTitle: short,
  phone: short,
  address: short,
  city: short,
  postcode: short,
  dateOfBirth: z.union([z.literal(''), z.iso.date('Enter a date.')]),
}
export type Detail = keyof typeof detailRules

export const detailForm = z.object(detailRules)

/** The profile as the form's text inputs hold it. */
export const asText = (p: Profile): Record<Detail, string> => ({
  name: p.user.name,
  jobTitle: p.user.jobTitle ?? '',
  phone: p.user.phone ?? '',
  address: p.address ?? '',
  city: p.city ?? '',
  postcode: p.postcode ?? '',
  dateOfBirth: p.dateOfBirth ?? '',
})

export const useProfile = () => useQuery({ queryKey: profileKey, queryFn: profileApi.get })

/** Saves changed details over the current ones, and lets the rest of the screen know. */
export function useSaveProfile() {
  const client = useQueryClient()
  const { permissions } = useSession()
  return async (profile: Profile, changed: Partial<Record<Detail, string>>) => {
    const next = { ...asText(profile), ...changed }
    const input = Object.fromEntries(Object.entries(next).map(([key, value]) => [key, key === 'name' ? value : value || null])) as ProfileInput
    const saved = await profileApi.save(input)
    client.setQueryData(profileKey, saved)
    client.setQueryData(sessionKey, { user: saved.user, permissions })
    await client.invalidateQueries({ queryKey: [...profileKey, 'activity'] })
    await client.invalidateQueries({ queryKey: ['users'] })
    toast.success('Your profile is saved.')
  }
}
