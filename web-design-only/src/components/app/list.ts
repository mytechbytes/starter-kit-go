// A list page is described, not built: its data, columns, filters and actions. <ListPage> does the rest.
import type { ReactNode } from 'react'

import type { Action } from '@/components/app/actions'
import type { Option } from '@/components/app/select-one'
import type { ListParams, ListResult } from '@/data/source'

export interface Column<T> {
  /** The data source's name for it, if it can be ordered by. */
  id: string
  label: string
  cell: (row: T) => ReactNode
  sortable?: boolean
  /** Cannot be hidden, and heads the card in the grid. Usually the first. */
  always?: boolean
}

export interface Filter {
  name: string
  label: string
  options: Option[]
}

export interface ListDefinition<T> {
  /** Names the list in the data cache and in saved preferences. */
  key: string
  fetch: (params: ListParams) => Promise<ListResult<T>>
  id: (row: T) => string
  /** A word for one row, used to name its controls, such as the operator's address. */
  name: (row: T) => string
  columns: Column<T>[]
  defaultSort: string
  filters?: Filter[]
  /** Shown in the search box; without it there is none. */
  search?: string
  actions?: Action<T>[]
  /** Rows that can be ticked for a bulk action. All, if not given. */
  selectable?: (row: T) => boolean
  /** Said when there is nothing at all. */
  empty: string
}

export const defineList = <T,>(definition: ListDefinition<T>) => definition
