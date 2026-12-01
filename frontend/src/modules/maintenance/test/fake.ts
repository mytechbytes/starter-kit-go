// Maintenance mode, as the server keeps it.
import { type Route, invalid, now, ok } from '@/test/fake-api/kit'

import type { MaintenanceSwitch } from '../schema'

const quiet = (): MaintenanceSwitch => ({ enabled: false, messages: {}, expectedEnd: null, startedAt: null, updatedAt: null, updatedBy: '' })

/** What a test may look at or change. */
export const kept = { maintenance: quiet() }

export function reset() {
  kept.maintenance = quiet()
}

export const routes: Route[] = [
  ['GET', '/maintenance', () => {
    const { enabled, messages, expectedEnd } = kept.maintenance
    return ok(enabled ? { enabled, messages, expectedEnd } : { enabled, messages: {}, expectedEnd: null })
  }],
  ['GET', '/admin/maintenance', ({ me }) => {
    me('platform:maintenance.mode.update')
    return ok(kept.maintenance)
  }],
  ['PUT', '/admin/maintenance', ({ body, me }) => {
    const self = me('platform:maintenance.mode.update')
    const enabled = body.enabled === true
    const expectedEnd = enabled ? (body.expectedEnd as string | null) : null
    if (expectedEnd && new Date(expectedEnd).getTime() <= Date.now()) invalid('expectedEnd', 'Choose a time still to come.')
    const messages = Object.fromEntries(Object.entries(body.messages as Record<string, string>).filter(([, text]) => text.trim()))
    const startedAt = !enabled ? null : (kept.maintenance.startedAt ?? now())
    kept.maintenance = { enabled, messages, expectedEnd, startedAt, updatedAt: now(), updatedBy: self.name }
    return ok(kept.maintenance)
  }],
]
