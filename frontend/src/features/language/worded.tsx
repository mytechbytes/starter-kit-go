import { useQuery } from '@tanstack/react-query'
import { Fragment, type ReactNode, useMemo } from 'react'

import { wordingApi } from '@/api'
import { useSessionQuery } from '@/auth/session'
import { Spinner } from '@/components/ui/spinner'
import { pickLanguage, useOfferedLanguages, wordingKey } from '@/features/language/model'
import { setWording } from '@/lib/i18n'
import { usePreferences } from '@/lib/preferences'

/** A short mark of what the texts are, so that the screens are drawn again only when they change. */
function mark(messages: Record<string, string>) {
  let hash = 0
  for (const [key, value] of Object.entries(messages)) {
    for (const text of [key, value]) for (let i = 0; i < text.length; i++) hash = (hash * 31 + text.charCodeAt(i)) | 0
  }
  return hash
}

/**
 * Words everything inside in the reader's language. The screens are made anew when the language or its wording changes,
 * so that none keeps a text from before.
 */
export function Worded({ children }: { children: ReactNode }) {
  const session = useSessionQuery().data
  const chosen = usePreferences((state) => (typeof state.items.language === 'string' ? state.items.language : undefined))
  const offered = useOfferedLanguages()
  const language = pickLanguage(session?.language, chosen, navigator.languages, offered.data)
  const wording = useQuery({
    queryKey: [...wordingKey, language],
    queryFn: () => wordingApi.messages(language),
    enabled: offered.data !== undefined,
    staleTime: 5 * 60_000,
  })
  const messages = wording.data?.messages
  const version = useMemo(() => (messages ? mark(messages) : 0), [messages])
  // Before the screens below read it. English needs no wording to begin with: it is what the texts are written in.
  setWording(language, messages ?? {})
  if (language !== 'en' && !messages && !wording.error && !offered.error) {
    return (
      <div role="status" aria-label="Loading" className="grid min-h-svh place-items-center">
        <Spinner className="size-6" />
      </div>
    )
  }
  return <Fragment key={`${language}:${version}`}>{children}</Fragment>
}
