// What the pages opened from an email share.
import { useQuery } from '@tanstack/react-query'
import { useLocation } from 'react-router-dom'

import { DataError } from '@/data/source'

/** The token of the link: after the "#", which browsers never send to a server. */
export function useLinkToken() {
  const { hash } = useLocation()
  return new URLSearchParams(hash.slice(1)).get('token') ?? ''
}

/** Asks once whether the link still works. `expired` once it is known not to. */
export function useCheckedLink<T>(kind: string, token: string, check: (token: string) => Promise<T>) {
  const query = useQuery({
    queryKey: ['link', kind, token],
    queryFn: () => check(token),
    enabled: token !== '',
    // Using the link ends it: asking again afterwards would wrongly report a problem.
    staleTime: Infinity,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  })
  const expired = token === '' || (query.error instanceof DataError && query.error.status === 410)
  return { ...query, expired }
}
