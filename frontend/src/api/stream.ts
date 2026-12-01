// Hears from the server that one's notifications changed, over Server-Sent Events. Nothing else travels this way: on
// hearing, the screens ask for what they show, as for any request.
import { apiUrl } from '@/api/config'

/** Calls `onChange` whenever there may be something new. Returns how to stop. */
export type Listener = (onChange: () => void) => () => void

const FIRST_WAIT = 2_000
const LONGEST_WAIT = 60_000

const overNetwork: Listener = (onChange) => {
  if (typeof EventSource === 'undefined') return () => {}
  let source: EventSource | undefined
  let retry: ReturnType<typeof setTimeout> | undefined
  let wait = FIRST_WAIT

  const close = () => {
    clearTimeout(retry)
    source?.close()
    source = undefined
  }
  const open = () => {
    // A browser allows a few open connections to one address, so a tab nobody sees holds none.
    if (document.visibilityState === 'hidden') return
    source = new EventSource(`${apiUrl}/notifications/stream`)
    // Also after reconnecting: something may have happened meanwhile.
    source.addEventListener('ready', () => {
      wait = FIRST_WAIT
      onChange()
    })
    source.addEventListener('changed', onChange)
    source.onerror = () => {
      // After a lost connection the browser comes back by itself; after a refusal it does not.
      if (source?.readyState !== EventSource.CLOSED) return
      close()
      retry = setTimeout(() => {
        // Asking for the news renews a sign-in that has run out, and then the stream is accepted again.
        onChange()
        open()
      }, wait)
      wait = Math.min(wait * 2, LONGEST_WAIT)
    }
  }
  const seenOrNot = () => {
    close()
    open()
  }
  document.addEventListener('visibilitychange', seenOrNot)
  open()
  return () => {
    document.removeEventListener('visibilitychange', seenOrNot)
    close()
  }
}

let listener = overNetwork

/** Hears from somewhere else, for tests. Without an argument, over the network again. */
export function setListener(next?: Listener) {
  listener = next ?? overNetwork
}

export const listen: Listener = (onChange) => listener(onChange)
