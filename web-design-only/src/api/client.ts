// Sends requests, keeps the sign-in token and checks every answer against the contract (schema.ts).
import type { z } from 'zod'

import { apiUrl, isDemo } from '@/api/config'
import { failure } from '@/api/schema'
import { type Sent, type Transport, httpTransport } from '@/api/transport'
import { DataError } from '@/data/source'

let transport: Transport | undefined
export function setTransport(next: Transport | undefined) {
  transport = next
}

async function chosen(): Promise<Transport> {
  // The demo server's code is only fetched when it is used.
  transport ??= isDemo ? (await import('@/api/mock/server')).demoServer : httpTransport(apiUrl)
  return transport
}

const KEY = 'session.token'
let held: string | undefined

/**
 * The bearer token, if the server gives one: kept for this browser tab only. A server that sets an HttpOnly cookie
 * instead is safer, and then nothing is kept here.
 */
export const token = {
  get(): string | undefined {
    try {
      return sessionStorage.getItem(KEY) ?? undefined
    } catch {
      return held
    }
  },
  set(value: string | undefined) {
    held = value
    try {
      if (value) sessionStorage.setItem(KEY, value)
      else sessionStorage.removeItem(KEY)
    } catch {
      // Storage is switched off: signed in until the page is reloaded.
    }
  },
}

let signedOut = () => {}
/** Called when the server says the session has ended. */
export function whenSignedOut(handler: () => void) {
  signedOut = handler
}

/** `answer` is the shape expected back; null for requests answered with no content. */
export async function request<S extends z.ZodType>(
  method: Sent['method'],
  path: string,
  answer: S | null,
  options: { query?: Sent['query']; body?: unknown } = {},
): Promise<z.output<S>> {
  const send = await chosen()
  let received
  try {
    received = await send({ method, path, ...options, token: token.get() })
  } catch {
    throw new DataError('Cannot reach the server.', {}, 0)
  }
  const { status, body } = received
  if (status >= 400) {
    const refusal = failure.safeParse(body)
    // A wrong password is not a session ending.
    if (status === 401 && path !== '/auth/login') {
      token.set(undefined)
      signedOut()
    }
    throw refusal.success
      ? new DataError(refusal.data.error.message, refusal.data.error.fields, status)
      : new DataError(`The server answered ${status}.`, {}, status)
  }
  if (!answer) return undefined as z.output<S>
  const parsed = answer.safeParse(body)
  if (!parsed.success) {
    const [issue] = parsed.error.issues
    const where = issue.path.join('.') || 'the whole answer'
    console.error(`${method} ${path} does not follow the contract`, parsed.error.issues)
    throw new DataError(`The answer to ${method} ${path} is not in the expected form (${where}: ${issue.message}).`, {}, status)
  }
  return parsed.data
}
