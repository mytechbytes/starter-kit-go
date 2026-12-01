import { currentLanguage } from '@/lib/i18n'

export interface Sent {
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  /** Such as "/users/u1". */
  path: string
  query?: Record<string, string>
  body?: unknown
}

export interface Received {
  status: number
  body: unknown
}

/** Takes a request somewhere and brings back the answer: over the network, or to a test's stand-in. */
export type Transport = (request: Sent) => Promise<Received>

export const httpTransport =
  (base: string): Transport =>
  async ({ method, path, query, body }) => {
    const search = query && Object.keys(query).length ? `?${new URLSearchParams(query)}` : ''
    const response = await fetch(`${base}${path}${search}`, {
      method,
      credentials: 'same-origin', // sign-in is held in HttpOnly cookies, which scripts never see
      headers: {
        Accept: 'application/json',
        // Other sites cannot send this without the server's permission, so the server requires it on changes.
        'X-Requested-With': 'XMLHttpRequest',
        // What the server says, it says in this language.
        'Accept-Language': currentLanguage(),
        // A form with a file sets its own type, which names the boundary between its parts.
        ...(body === undefined || body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : body instanceof FormData ? body : JSON.stringify(body),
    })
    const text = await response.text()
    let answer: unknown
    try {
      answer = text ? JSON.parse(text) : undefined
    } catch {
      answer = undefined // such as a proxy's error page
    }
    return { status: response.status, body: answer }
  }
