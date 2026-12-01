// Where a list is: its page, order, search and filters. Kept in the address, so it survives reloading, works with the
// back button and can be sent to a colleague.
import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'

import type { ListDefinition } from '@/components/app/list'

export const SEARCH_AFTER_MS = 300

export function useListState<T>(list: ListDefinition<T>) {
  const [address, setAddress] = useSearchParams()
  const page = Math.max(1, Math.floor(Number(address.get('page'))) || 1)
  const sort = address.get('sort') ?? list.defaultSort
  const search = address.get('q') ?? ''
  const filters = Object.fromEntries(
    (list.filters ?? [])
      .map((f) => [f.name, address.get(f.name) ?? ''] as const)
      // An address typed or kept from before may hold a value that no longer exists.
      .filter(([name, value]) => list.filters!.find((f) => f.name === name)!.options.some((o) => o.value === value)),
  )

  /** Changes the address. Anything but turning the page goes back to the first one. */
  const change = useCallback(
    (patch: Record<string, string>) => {
      setAddress(
        (current) => {
          const next = new URLSearchParams(current)
          if (!('page' in patch)) next.delete('page')
          for (const [name, value] of Object.entries(patch)) {
            if (value && !(name === 'page' && value === '1')) next.set(name, value)
            else next.delete(name)
          }
          return next
        },
        { replace: true },
      )
    },
    [setAddress],
  )

  // The box shows what is typed at once; the list follows after a short pause.
  const [typed, setTyped] = useState(search)
  useEffect(() => {
    if (typed.trim() === search) return
    const timer = setTimeout(() => change({ q: typed.trim() }), SEARCH_AFTER_MS)
    return () => clearTimeout(timer)
  }, [typed, search, change])

  return { page, sort, search, filters, typed, setTyped, change }
}
