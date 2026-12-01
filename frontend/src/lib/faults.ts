// Faults in this browser, told to the server, which logs them and passes them to the error tracking service. Nothing is
// loaded from, or sent to, anywhere else. What a page shows and what was typed are not sent; of the address, only the
// path.
import { faultsApi } from '@/api'
import { DataError } from '@/data/source'

/** At most this many from one load of the application: a fault that repeats says nothing new. */
export const faultsPerLoad = 5

let told = new Set<string>()
/** Starts counting again, for tests. */
export function forgetFaults() {
  told = new Set()
}

/** A page's own file that could not be fetched: usually the application was updated since it was opened. */
export const isMissingPage = (error: unknown) =>
  error instanceof Error && /dynamically imported module|Importing a module script failed|Failed to load module script|Unable to preload/i.test(error.message)

export function reportFault(error: unknown) {
  // A refusal from the server is an answer, not a fault of the application: the screens show it.
  if (error instanceof DataError) return
  const fault = error instanceof Error ? error : new Error(String(error))
  const message = (fault.message || fault.name).slice(0, 2000)
  if (told.has(message) || told.size >= faultsPerLoad) return
  told.add(message)
  // If telling fails there is nobody left to tell.
  void faultsApi
    .report({
      kind: fault.name.slice(0, 100),
      message,
      stack: (fault.stack ?? '').slice(0, 8000),
      page: window.location.pathname.slice(0, 200),
    })
    .catch(() => {})
}

/** Hears of faults nothing else catches, such as one in a handler of a click. Returns how to stop. */
export function watchFaults() {
  const thrown = (event: ErrorEvent) => {
    // Without the error itself there is nothing to act on: a browser extension's, or a notice of the browser's own.
    if (event.error) reportFault(event.error)
  }
  const refused = (event: PromiseRejectionEvent) => {
    if (event.reason instanceof Error) reportFault(event.reason)
  }
  window.addEventListener('error', thrown)
  window.addEventListener('unhandledrejection', refused)
  return () => {
    window.removeEventListener('error', thrown)
    window.removeEventListener('unhandledrejection', refused)
  }
}
