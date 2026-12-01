// The modules this application is built with: whatever folders src/modules holds. Taking one out is deleting its folder.
import { useQuery } from '@tanstack/react-query'

import { authApi } from '@/api'

import type { AppModule, Names } from './module'

const found = import.meta.glob<AppModule>('../modules/*/module.tsx', { eager: true, import: 'default' })

export const modules: AppModule[] = Object.values(found).sort((a, b) => a.name.localeCompare(b.name))

/**
 * Something put together from what the modules add, the first time it is asked for. A module's own files may use the
 * core, so nothing in the core asks what the modules add while it is still being read: the modules may not be there yet.
 */
export function once<T>(make: () => T) {
  let made: { value: T } | undefined
  return () => (made ??= { value: make() }).value
}

/** Everything the modules add to one place, each knowing which module it came from. */
export function added<K extends 'screens' | 'menu' | 'menuGroups' | 'notices' | 'panels' | 'teamTabs' | 'settingsSections' | 'searchKinds' | 'teamFacts'>(place: K) {
  return modules.flatMap((m) => (m[place] ?? []).map((item) => ({ ...(item as NonNullable<AppModule[K]>[number]), module: m.name })))
}

/** The words modules give for names of one sort. */
export const named = (sort: keyof Names): Record<string, string> => Object.assign({}, ...modules.map((m) => m.names?.[sort] ?? {}))

export const configKey = ['auth-config']

const useServer = () => useQuery({ queryKey: configKey, queryFn: authApi.config, staleTime: 60_000 })

/**
 * Answers whether the server has a module too; always, where none is named. As with feature flags: until it is known it
 * counts as absent, so that nothing appears only to vanish, and if it cannot be asked as there, since the server has the
 * last word.
 */
export function useModuleCheck() {
  const { data, error, isPending } = useServer()
  const has = (name?: string) => name === undefined || (data ? data.modules.includes(name) : error !== null)
  return { has, isPending }
}
