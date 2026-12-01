// What the screens do with the outcome of signing in or joining.
import { useQueryClient } from '@tanstack/react-query'
import { useCallback } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'

import type { AuthResult } from '@/api'
import { sessionKey } from '@/auth/session'

export function useEnter() {
  const client = useQueryClient()
  const navigate = useNavigate()
  const { search } = useLocation()
  return useCallback(
    (result: AuthResult) => {
      if (result.session) {
        client.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' && q.queryKey[0] !== 'link' }) // nothing of the last person
        client.setQueryData(sessionKey, result.session) // the guard moves on from here
      } else if (result.status === 'registration_required') {
        client.removeQueries({ queryKey: ['registration'] })
        navigate(`/complete-profile${search}`)
      } else if (result.status === 'mfa_required') {
        client.removeQueries({ queryKey: ['second-step'] })
        navigate(`/two-factor${search}`)
      }
    },
    [client, navigate, search],
  )
}
