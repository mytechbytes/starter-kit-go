// Sends requests, renews the sign-in when it runs out and checks every answer against the contract (schema.ts).
import type { z } from 'zod'

import { apiUrl } from '@/api/config'
import { failure } from '@/api/schema'
import { type Received, type Sent, type Transport, httpTransport } from '@/api/transport'
import { DataError } from '@/data/source'
import { tr } from '@/lib/i18n'

const network = httpTransport(apiUrl)
let transport: Transport = network
/** Sends requests somewhere else, for tests. Without an argument, over the network again. */
export function setTransport(next?: Transport) {
  transport = next ?? network
}

let viewEnded = () => {}
/** Called when the server says that a view of someone else's account no longer holds. */
export function whenViewEnded(handler: () => void) {
  viewEnded = handler
}

/** What was asked while viewing as someone must not be asked again as whoever was looking. */
const endsView = ({ status, body }: Received) => status === 401 && failure.safeParse(body).data?.error.code === 'support_ended'

let signedOut = () => {}
/** Called when the server says the session has ended. */
export function whenSignedOut(handler: () => void) {
  signedOut = handler
}

async function deliver(sent: Sent): Promise<Received> {
  try {
    return await transport(sent)
  } catch {
    throw new DataError(tr('Cannot reach the server.'), {}, 0)
  }
}

/** These answer 401 for reasons of their own: there is no session to renew, and none has ended. */
const outsideSession = (path: string) =>
  ['/auth/login', '/auth/register', '/auth/refresh', '/auth/logout'].includes(path) || path.startsWith('/auth/password/') || path.startsWith('/auth/invitations/')

let renewing: Promise<boolean> | undefined
/** Asks for new sign-in cookies. Requests refused together share one attempt, as each refresh token works only once. */
function renew() {
  renewing ??= deliver({ method: 'POST', path: '/auth/refresh' })
    .then(({ status }) => {
      if (status < 300) return true
      if (status === 401 || status === 403 || status === 404) return false
      // A fault or a limit says nothing about the session: report it, and keep the person signed in.
      throw new DataError(tr('The server answered {status}.', { status }), {}, status)
    })
    .finally(() => {
      renewing = undefined
    })
  return renewing
}

/** `answer` is the shape expected back; null for requests answered with no content. */
export async function request<S extends z.ZodType>(
  method: Sent['method'],
  path: string,
  answer: S | null,
  options: { query?: Sent['query']; body?: unknown } = {},
): Promise<z.output<S>> {
  const sent = { method, path, ...options }
  let received = await deliver(sent)
  // A refused request changed nothing, so it is safe to send again.
  if (!endsView(received) && received.status === 401 && !outsideSession(path) && (await renew())) received = await deliver(sent)

  const { status, body } = received
  if (endsView(received)) {
    viewEnded()
    const { message, code } = failure.parse(body).error
    throw new DataError(message, {}, status, code)
  }
  if (status >= 400) {
    const refusal = failure.safeParse(body)
    if (status === 401 && !outsideSession(path)) signedOut()
    if (!refusal.success) throw new DataError(tr('The server answered {status}.', { status }), {}, status)
    const { message, fields, code } = refusal.data.error
    throw new DataError(message, fields, status, code)
  }
  if (!answer) return undefined as z.output<S>
  const parsed = answer.safeParse(body)
  if (!parsed.success) {
    const [issue] = parsed.error.issues
    const where = issue.path.join('.') || tr('the whole answer')
    console.error(`${method} ${path} does not follow the contract`, parsed.error.issues)
    throw new DataError(tr('The answer to {method} {path} is not in the expected form ({where}: {message}).', { method, path, where, message: issue.message }), {}, status)
  }
  return parsed.data
}
