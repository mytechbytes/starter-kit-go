// The check that a person is asking: Cloudflare Turnstile, where the server says it is set up. Its script is loaded
// from Cloudflare only on a form that asks for it.
import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useRef, useState } from 'react'

import { authApi } from '@/api'
import { Problem } from '@/components/app/page'
import { DataError } from '@/data/source'
import { currentLanguage, msg, tr } from '@/lib/i18n'

interface Widget {
  render: (container: HTMLElement, options: Record<string, unknown>) => string
  reset: (id: string) => void
  remove: (id: string) => void
}

const script = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
let loading: Promise<Widget> | undefined

/** Kept together so that a test can stand in for Cloudflare. */
export const turnstile = {
  load: (): Promise<Widget> =>
    (loading ??= new Promise<Widget>((resolve, reject) => {
      const tag = Object.assign(document.createElement('script'), { src: script, async: true })
      const failed = () => {
        // The next form tries again.
        loading = undefined
        tag.remove()
        reject(new Error('turnstile'))
      }
      tag.onload = () => {
        const widget = (window as unknown as { turnstile?: Widget }).turnstile
        if (widget) resolve(widget)
        else failed()
      }
      tag.onerror = failed
      document.head.append(tag)
    })),
}

function Challenge({ siteKey, action, onToken, round }: { siteKey: string; action: string; onToken: (token: string) => void; round: number }) {
  const box = useRef<HTMLDivElement>(null)
  const shown = useRef<{ widget: Widget; id: string }>(undefined)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let gone = false
    turnstile.load().then(
      (widget) => {
        if (gone || !box.current) return
        const id = widget.render(box.current, {
          sitekey: siteKey,
          action,
          language: currentLanguage(),
          theme: document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light',
          size: 'flexible',
          callback: (token: string) => onToken(token),
          'expired-callback': () => onToken(''),
          'error-callback': () => onToken(''),
        })
        shown.current = { widget, id }
      },
      () => !gone && setFailed(true),
    )
    return () => {
      gone = true
      if (shown.current) shown.current.widget.remove(shown.current.id)
      shown.current = undefined
    }
  }, [siteKey, action]) // eslint-disable-line react-hooks/exhaustive-deps

  // An answer works once: after each try the widget starts again.
  useEffect(() => {
    if (round > 0 && shown.current) shown.current.widget.reset(shown.current.id)
  }, [round])

  if (failed) return <Problem>{tr('The check that you are a person could not be loaded. Allow challenges.cloudflare.com, then reload the page.')}</Problem>
  return <div ref={box} role="group" aria-label={tr(msg('Confirm that you are a person'))} className="min-h-16 w-full" />
}

/**
 * The check for one form. Put `widget` among the form's fields and send through `check`. It is shown at once where
 * `always`, and otherwise once the server asks for it.
 */
export function useCaptcha(action: 'register' | 'sign_in' | 'email' | 'phone_code', always = false) {
  const config = useQuery({ queryKey: ['auth-config'], queryFn: authApi.config })
  const [asked, setAsked] = useState(false)
  const [round, setRound] = useState(0)
  const token = useRef('')
  const siteKey = config.data?.captcha?.siteKey
  const shown = siteKey !== undefined && (always || asked)

  const check = useCallback(async <T,>(send: (captchaToken: string | undefined) => Promise<T>) => {
    const used = token.current
    try {
      return await send(used || undefined)
    } catch (error) {
      if (error instanceof DataError && error.code === 'captcha_required') setAsked(true)
      throw error
    } finally {
      if (used) {
        token.current = ''
        setRound((n) => n + 1)
      }
    }
  }, [])

  return {
    check,
    widget: shown ? <Challenge siteKey={siteKey} action={action} round={round} onToken={(t) => (token.current = t)} /> : null,
  }
}
