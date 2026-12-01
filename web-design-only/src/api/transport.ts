export interface Sent {
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  /** Such as "/users/u1". */
  path: string
  query?: Record<string, string>
  body?: unknown
  token?: string
}

export interface Received {
  status: number
  body: unknown
}

/** Takes a request somewhere and brings back the answer: over the network, or to the demo server. */
export type Transport = (request: Sent) => Promise<Received>

export const httpTransport =
  (base: string): Transport =>
  async ({ method, path, query, body, token }) => {
    const search = query && Object.keys(query).length ? `?${new URLSearchParams(query)}` : ''
    const response = await fetch(`${base}${path}${search}`, {
      method,
      credentials: 'include', // for a server that signs people in with a cookie
      headers: {
        Accept: 'application/json',
        // Other sites cannot send this without the server's permission: a server using cookies should require it.
        'X-Requested-With': 'XMLHttpRequest',
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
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
