// How this person likes the screens: columns, page size, table or grid, the sidebar. Kept in the browser unless the
// application gives another place with usePreferences.getState().use(storage).
import { useCallback, useMemo } from 'react'
import { z } from '@/lib/zod'
import { create } from 'zustand'

import { toast } from '@/lib/toast'
import { tr } from '@/lib/i18n'

export interface PreferenceStorage {
  /** Everything saved before. */
  load: () => Record<string, unknown> | Promise<Record<string, unknown>>
  save: (key: string, value: unknown) => void | Promise<void>
}

const STORE = 'dashboard.preferences'

/** The browser's own storage, which may be switched off or hold something else. */
export const browserStorage: PreferenceStorage = {
  load: () => {
    try {
      const saved: unknown = JSON.parse(localStorage.getItem(STORE) ?? '{}')
      return typeof saved === 'object' && saved !== null ? (saved as Record<string, unknown>) : {}
    } catch {
      return {}
    }
  },
  save: (key, value) => {
    localStorage.setItem(STORE, JSON.stringify({ ...(browserStorage.load() as object), [key]: value }))
  },
}

interface Store {
  items: Record<string, unknown>
  storage: PreferenceStorage
  set: (key: string, value: unknown) => void
  use: (storage: PreferenceStorage) => Promise<void>
}

export const usePreferences = create<Store>()((set, get) => ({
  items: browserStorage.load() as Record<string, unknown>,
  storage: browserStorage,
  set: (key, value) => {
    set((state) => ({ items: { ...state.items, [key]: value } }))
    // The screen has changed already; only remembering it can fail.
    void (async () => get().storage.save(key, value))().catch(() => toast.error(tr('Your screen settings could not be saved.')))
  },
  use: async (storage) => set({ storage, items: await storage.load() }),
}))

export const PAGE_SIZES = [10, 25, 50, 100]

// Whatever is stored, the screen gets something it can use.
const table = z.object({
  hidden: z.array(z.string()).catch([]),
  pageSize: z.number().refine((n) => PAGE_SIZES.includes(n)).catch(10),
  view: z.enum(['table', 'grid']).catch('table'),
})

export type TablePreferences = z.output<typeof table>

export function useTablePreferences(list: string) {
  const key = `table.${list}`
  const stored = usePreferences((state) => state.items[key])
  const save = usePreferences((state) => state.set)
  const value = useMemo(() => table.parse(typeof stored === 'object' && stored !== null ? stored : {}), [stored])
  const change = useCallback((patch: Partial<TablePreferences>) => save(key, { ...value, ...patch }), [key, save, value])
  return [value, change] as const
}
