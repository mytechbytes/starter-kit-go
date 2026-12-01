// Pages, searches, filters and orders a list in memory, as a server does with its database.
import type { ListResult } from '@/data/source'

type Value = string | number | null

export interface Listing<T> {
  /** The text a search looks in. */
  text: (row: T) => string
  /** For each filter, the row's value to compare with the chosen one. */
  filters?: Record<string, (row: T) => string>
  /** For each column that can be ordered by, the row's value. */
  sorts: Record<string, (row: T) => Value>
}

function compare(a: Value, b: Value, direction: number) {
  // Empty values go last in either direction.
  if (a === null || b === null) return a === b ? 0 : a === null ? 1 : -1
  return direction * (typeof a === 'number' && typeof b === 'number' ? a - b : String(a).localeCompare(String(b)))
}

export function queryList<T>(rows: T[], query: Record<string, string>, { text, filters = {}, sorts }: Listing<T>): ListResult<T> {
  const page = Math.max(1, Number(query.page) || 1)
  const pageSize = Math.min(100, Math.max(1, Number(query.pageSize) || 10))
  const wanted = (query.q ?? '').toLowerCase()
  const matching = rows.filter(
    (row) => text(row).toLowerCase().includes(wanted) && Object.entries(filters).every(([name, of]) => !query[name] || of(row) === query[name]),
  )
  const sort = query.sort ?? ''
  const descending = sort.startsWith('-')
  const by = sorts[descending ? sort.slice(1) : sort]
  if (by) matching.sort((a, b) => compare(by(a), by(b), descending ? -1 : 1))
  return { items: matching.slice((page - 1) * pageSize, page * pageSize), total: matching.length, page, pageSize }
}
