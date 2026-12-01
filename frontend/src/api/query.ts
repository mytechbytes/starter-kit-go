// What requests are written with.
import type { ListParams } from '@/data/source'

export const id = encodeURIComponent

/** An address of one team's. */
export const at = (teamId: string, rest = '') => `/teams/${id(teamId)}${rest}`

/** A list's page, order, search and filters, as the server takes them. */
export function listQuery({ page, pageSize, sort, search, filters }: ListParams) {
  const query: Record<string, string> = { page: String(page), pageSize: String(pageSize), sort }
  if (search) query.q = search
  for (const [name, value] of Object.entries(filters)) if (value) query[name] = value
  return query
}
