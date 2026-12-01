// What only the demo can do, for the screens that help someone try it. A real server must never answer with a link.
import { isDemo } from '@/api/config'
import type { LinkKind } from '@/api/mock/server'

export type { LinkKind }

/** The link in the demo's newest email to this address; null with a real server, or if none was sent. */
export async function demoLink(email: string, kind: LinkKind) {
  if (!isDemo) return null
  const { demoMail } = await import('@/api/mock/server')
  return demoMail(email, kind)
}
