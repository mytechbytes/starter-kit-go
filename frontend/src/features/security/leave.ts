import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'

import { farewellKey, sessionKey } from '@/auth/session'
import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

/** Ends the sign-in here after the account has gone, or every sign-in has, and says what happened. */
export function useLeave() {
  const client = useQueryClient()
  const navigate = useNavigate()
  return (notice: string) => {
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' })
    client.setQueryData(farewellKey, notice)
    client.setQueryData(sessionKey, null)
    navigate('/sign-in', { replace: true })
  }
}

/** After signing out to sign in again: the guard sends the person to sign in, and brings them back here afterwards. */
export function useSignInAgain() {
  const client = useQueryClient()
  return () => {
    client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' }) // a farewell would forget where we were
    client.setQueryData(sessionKey, null)
    toast.info(tr('Sign in again to continue.'))
  }
}
