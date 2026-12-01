// Who is signed in and what they may do. The screens hide what a person may not do; the server is what stops them.
import { useQuery } from '@tanstack/react-query'
import { createContext, useContext } from 'react'

import { type Session, authApi } from '@/api'
import { DataError } from '@/data/source'

export const sessionKey = ['session']
/** What the sign-in page says to someone who has just left, such as that their account is deleted. */
export const farewellKey = ['farewell']

/** The session; null once it is known that nobody is signed in. */
export const useSessionQuery = () =>
  useQuery({
    queryKey: sessionKey,
    queryFn: async (): Promise<Session | null> => {
      try {
        return await authApi.me()
      } catch (error) {
        if (error instanceof DataError && error.status === 401) return null
        throw error
      }
    },
    staleTime: 60_000,
  })

export const SessionContext = createContext<Session | null>(null)

/** For screens behind sign-in. */
export function useSession() {
  const session = useContext(SessionContext)
  if (!session) throw new Error('useSession needs a signed-in screen')
  return session
}

/** `can('users.update')`. Without a permission, anyone signed in may. */
export function useCan() {
  const { permissions } = useSession()
  return (permission?: string) => permission === undefined || permissions.includes(permission)
}

/** Where to go after signing in: only an address within this application. */
export const safeNext = (next: string | null) => (next && next.startsWith('/') && !next.startsWith('//') && !next.startsWith('/\\') ? next : '/')
