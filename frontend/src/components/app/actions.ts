// What can be done to the rows of a list. One definition serves a row's menu and the bar for ticked rows.
import { useQueryClient } from '@tanstack/react-query'
import type { LucideIcon } from 'lucide-react'
import { useCallback, useState } from 'react'

import { type Question, confirm } from '@/components/app/confirm'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'

export interface Action<T> {
  id: string
  label: string
  icon?: LucideIcon
  destructive?: boolean
  /** Also offered for several ticked rows at once. */
  bulk?: boolean
  /** Left out for rows it makes no sense for. */
  available?: (row: T) => boolean
  /** Asked before going ahead. */
  confirm?: (rows: T[]) => Omit<Question, 'destructive'>
  run: (rows: T[]) => unknown
  /** Said once it has worked. */
  done?: (rows: T[]) => string
}

export const rowsFor = <T,>(action: Action<T>, rows: T[]) => (action.available ? rows.filter(action.available) : rows)

/** Runs actions on a list's rows: asks, runs, says how it went and reads the list again. */
export function useRunAction(list: string) {
  const client = useQueryClient()
  const [busy, setBusy] = useState(false)
  const run = useCallback(
    async <T,>(action: Action<T>, chosen: T[]) => {
      const rows = rowsFor(action, chosen)
      if (rows.length === 0) return false
      if (action.confirm && !(await confirm({ ...action.confirm(rows), destructive: action.destructive }))) return false
      setBusy(true)
      let worked = false
      try {
        await action.run(rows)
        worked = true
        if (action.done) toast.success(action.done(rows))
      } catch (error) {
        toast.error(messageOf(error))
      }
      // Also after a failure, so that the screen shows what is true now.
      await client.invalidateQueries({ queryKey: [list] })
      setBusy(false)
      return worked
    },
    [client, list],
  )
  return { run, busy }
}
