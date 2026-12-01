// Which language the screens are read in, and choosing it.
import { useQuery, useQueryClient } from '@tanstack/react-query'

import { type OfferedLanguages, type Session, wordingApi } from '@/api'
import { sessionKey, useSessionQuery } from '@/auth/session'
import { currentLanguage, tr } from '@/lib/i18n'
import { messageOf } from '@/lib/format'
import { usePreferences } from '@/lib/preferences'
import { toast } from '@/lib/toast'

export const languagesKey = ['languages']
export const wordingKey = ['wording']

export const useOfferedLanguages = () => useQuery({ queryKey: languagesKey, queryFn: wordingApi.offered, staleTime: 5 * 60_000 })

/** The languages as a drop-down shows them, each in its own writing. `kept` stays listed though no longer offered. */
export function useLanguageOptions(kept?: string) {
  const { data } = useOfferedLanguages()
  const options = (data?.languages ?? []).map((l) => ({ value: l.code, label: l.nativeName }))
  if (kept && data && !options.some((o) => o.value === kept)) options.push({ value: kept, label: kept })
  return options
}

/**
 * The language to read in: the signed-in person's; else the one chosen in this browser; else the browser's own; else the
 * installation's. Only one on offer.
 */
export function pickLanguage(own: string | undefined, chosen: string | undefined, browser: readonly string[], offered?: OfferedLanguages) {
  if (!offered) return own ?? chosen ?? 'en'
  const codes = offered.languages.map((l) => l.code)
  const wanted = [own, chosen, ...browser.flatMap((tag) => [tag, tag.split('-')[0]]), offered.default]
  return wanted.find((code) => code !== undefined && codes.includes(code)) ?? 'en'
}

/** Changes the language: for this browser, and for the account of whoever is signed in. */
export function useChooseLanguage() {
  const client = useQueryClient()
  const session = useSessionQuery().data
  const remember = usePreferences((state) => state.set)
  return async (language: string) => {
    if (language === currentLanguage()) return
    if (session) {
      try {
        await wordingApi.choose(language)
      } catch (error) {
        toast.error(`${tr('Your language could not be saved.')} ${messageOf(error)}`)
        return
      }
    }
    remember('language', language)
    client.setQueryData<Session | null>(sessionKey, (now) => now && { ...now, language })
    await client.invalidateQueries({ queryKey: ['profile'] })
  }
}
