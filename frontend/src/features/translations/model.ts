// What the administrators' translation screens share.
import { useQueryClient } from '@tanstack/react-query'

import type { Platform, TranslationState } from '@/api'
import { wordingKey, languagesKey } from '@/features/language/model'
import { msg } from '@/lib/i18n'

export const translationsKey = ['translations']

export const platformNames: Record<Platform, string> = {
  web: msg('Web screens'),
  mobile: msg('Mobile app'),
  server: msg('Server messages'),
}

export const platformOptions = Object.entries(platformNames).map(([value, label]) => ({ value, label }))

export const stateNames: Record<TranslationState, [tone: 'good' | 'info' | 'warn' | 'plain', label: string]> = {
  shipped: ['plain', msg('Built-in')],
  changed: ['info', msg('Changed')],
  added: ['good', msg('Added')],
  missing: ['warn', msg('Missing')],
}

/** Reads again whatever a change to wording or languages touches, the screens' own words included. */
export function useWordingChanged() {
  const client = useQueryClient()
  // The lists of texts are kept under names that begin with "translations:", one for each program and language.
  return () =>
    Promise.all([
      client.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith(translationsKey[0]) }),
      ...[wordingKey, languagesKey].map((queryKey) => client.invalidateQueries({ queryKey })),
    ])
}
