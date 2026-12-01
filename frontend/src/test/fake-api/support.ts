// Viewing as someone else, and pushed notifications, as the server keeps them.
import { type Route, done, newId, now, ok } from './kit'


/** What a test may look at or change. */
export const support = {
  /** Whether browsers can be pushed to, and which take whose notifications. */
  push: { available: true, devices: [] as { id: string; userId: string; endpoint: string; name: string; createdAt: string; sessionOf: string }[] },
  /** Set while someone views the application as another: who looks, and until when. */
  view: null as { viewerId: string; endsAt: string; reason: string } | null,
}
export function resetSupport() {
  support.push = { available: true, devices: [] }
  support.view = null
}

export const supportRoutes: Route[] = [
  ['GET', '/notifications/push', ({ me }) => {
    const self = me()
    const { available, devices } = support.push
    return ok({
      available,
      publicKey: available ? 'BPb1c3Rlc3Qta2V5' : '',
      devices: devices.filter((d) => d.userId === self.id).map((d) => ({ id: d.id, name: d.name, createdAt: d.createdAt, current: d.sessionOf === self.id })),
    })
  }],
  ['POST', '/notifications/push/devices', ({ me, body }) => {
    const self = me()
    const endpoint = String(body.endpoint)
    support.push.devices = [
      { id: newId('pd'), userId: self.id, endpoint, name: 'Chrome on macOS', createdAt: now(), sessionOf: self.id },
      ...support.push.devices.filter((d) => d.endpoint !== endpoint),
    ]
    return done
  }],
  ['POST', '/notifications/push/refresh', ({ me, body }) => {
    const self = me()
    const found = support.push.devices.find((d) => d.endpoint === body.endpoint && d.userId === self.id)
    if (found) found.sessionOf = self.id
    return ok({ registered: found !== undefined })
  }],
  ['DELETE', '/notifications/push/devices/:id', ({ me, params }) => {
    const self = me()
    support.push.devices = support.push.devices.filter((d) => !(d.id === params[0] && d.userId === self.id))
    return done
  }],
]
