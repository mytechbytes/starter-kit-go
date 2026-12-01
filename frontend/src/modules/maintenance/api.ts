// The requests about maintenance mode.
import { request } from '@/api/client'

import * as s from './schema'

export * from './schema'

export const maintenanceApi = {
  /** Anyone may ask. */
  state: () => request('GET', '/maintenance', s.maintenance),
  show: () => request('GET', '/admin/maintenance', s.maintenanceSwitch),
  set: (body: { enabled: boolean; messages: Record<string, string>; expectedEnd: string | null }) =>
    request('PUT', '/admin/maintenance', s.maintenanceSwitch, { body }),
}
