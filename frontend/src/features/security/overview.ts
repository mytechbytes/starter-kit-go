import { useQuery, useQueryClient } from '@tanstack/react-query'

import { securityApi } from '@/api'
import { sessionKey } from '@/auth/session'
import { profileKey } from '@/features/account/fields'

export const securityKey = ['security']

export const useOverview = () => useQuery({ queryKey: [...securityKey, 'overview'], queryFn: securityApi.overview })

/** After a change to how the account is signed in to: the settings, the session and the profile are read again. */
export function useSecurityChanged() {
  const client = useQueryClient()
  return () =>
    Promise.all([securityKey, sessionKey, profileKey].map((queryKey) => client.invalidateQueries({ queryKey })))
}
