import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { type ColumnDef, type RowSelectionState, columnVisibilityFeature, rowSelectionFeature, tableFeatures, useTable } from '@tanstack/react-table'
import { ArrowDownIcon, ArrowUpIcon, ChevronsUpDownIcon, Columns3Icon, EllipsisIcon, LayoutGridIcon, ListFilterIcon, PlusIcon, TableIcon } from 'lucide-react'
import { type ReactNode, useEffect, useMemo, useState } from 'react'

import { type Action, rowsFor, useRunAction } from '@/components/app/actions'
import { SelectOne } from '@/components/app/select-one'
import type { Column, ListDefinition } from '@/components/app/list'
import { useListState } from '@/components/app/list-state'
import { PageHeader, Problem } from '@/components/app/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { count, messageOf } from '@/lib/format'
import { PAGE_SIZES, useTablePreferences } from '@/lib/preferences'
import { cn } from '@/lib/utils'
import { msg, tr } from '@/lib/i18n'

const features = tableFeatures({ columnVisibilityFeature, rowSelectionFeature })
const none: never[] = []

export function ListPage<T extends object>({ above, section, title, description, list, create, actions, children }: {
  /** The list is a part of the page that `above` heads. */
  section?: boolean
  /** Shown over the heading, such as the tabs of what the list belongs to. */
  above?: ReactNode
  title: string
  description?: ReactNode
  list: ListDefinition<T>
  /** The header's button for adding one. */
  create?: { label: string; onClick: () => void }
  /** More buttons for the header. */
  actions?: ReactNode
  /** Dialogs the page's actions open. */
  children?: ReactNode
}) {
  const { page, sort, search, filters, typed, setTyped, change } = useListState(list)
  const [preferences, prefer] = useTablePreferences(list.key)
  const params = { page, pageSize: preferences.pageSize, sort, search, filters }
  const asked = JSON.stringify(params)
  const query = useQuery({
    queryKey: [list.key, 'list', params],
    queryFn: () => list.fetch(params),
    placeholderData: keepPreviousData, // the old page stays while the next one loads
  })
  const rows: T[] = query.data?.items ?? none
  const total = query.data?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / preferences.pageSize))

  // Rows that went away may leave the page empty.
  useEffect(() => {
    if (query.data && !query.isPlaceholderData && page > pages) change({ page: String(pages) })
  }, [query.data, query.isPlaceholderData, page, pages, change])

  // Ticks belong to what is on the screen: a different page or filter starts without any.
  const [ticks, setTicks] = useState<{ asked: string; ids: RowSelectionState }>({ asked, ids: {} })
  const selection = ticks.asked === asked ? ticks.ids : {}

  const columns = useMemo<ColumnDef<typeof features, T>[]>(
    () => list.columns.map((column) => ({ id: column.id, header: tr(column.label) })),
    [list.columns],
  )
  const visibility = Object.fromEntries(list.columns.map((c) => [c.id, c.always === true || !preferences.hidden.includes(c.id)]))
  const bulk = (list.actions ?? []).filter((a) => a.bulk)
  const table = useTable({
    features,
    columns,
    data: rows,
    getRowId: list.id,
    state: { columnVisibility: visibility, rowSelection: selection },
    onRowSelectionChange: (update) => setTicks({ asked, ids: typeof update === 'function' ? update(selection) : update }),
    enableRowSelection: (row) => bulk.length > 0 && (list.selectable?.(row.original) ?? true),
  })
  const shown = list.columns.filter((c) => visibility[c.id])
  const selected = table.getRowModel().rows.filter((row) => selection[row.id] && row.getCanSelect()).map((row) => row.original)
  const selectable = table.getRowModel().rows.filter((row) => row.getCanSelect())
  const allTicked = selectable.length > 0 && selected.length === selectable.length
  const tickAll = (yes: boolean) => setTicks({ asked, ids: yes ? Object.fromEntries(selectable.map((row) => [row.id, true as const])) : {} })

  const { run, busy } = useRunAction(list.key)
  const act = async (action: Action<T>, chosen: T[]) => {
    if ((await run(action, chosen)) && chosen.length > 1) tickAll(false)
  }

  const [filtering, setFiltering] = useState(false)
  const filterCount = Object.keys(filters).length
  const serial = (index: number) => ((query.data?.page ?? 1) - 1) * (query.data?.pageSize ?? preferences.pageSize) + index + 1
  const narrowed = search !== '' || filterCount > 0

  const tick = (row: ReturnType<typeof table.getRowModel>['rows'][number]) => (
    <Checkbox
      aria-label={tr('Select {value}', { value: list.name(row.original) })}
      checked={row.getIsSelected()}
      disabled={!row.getCanSelect()}
      onCheckedChange={(yes) => row.toggleSelected(yes)}
    />
  )
  const menu = (row: T) => <RowMenu row={row} name={list.name(row)} actions={list.actions ?? []} busy={busy} onPick={(a) => act(a, [row])} />

  return (
    <>
      {above}
      <PageHeader
        section={section}
        title={title}
        description={description}
        actions={
          <>
            {actions}
            {list.filters && (
              <Button variant="outline" onClick={() => setFiltering(true)}>
                <ListFilterIcon />
            {tr('Filters')}
                {filterCount > 0 && <Badge>{filterCount}</Badge>}
              </Button>
            )}
            {create && (
              <Button onClick={create.onClick}>
                <PlusIcon />
                {tr(create.label)}
              </Button>
            )}
          </>
        }
      />

      {query.error && <Problem retry={() => void query.refetch()}>{messageOf(query.error)}</Problem>}

      <div className="flex flex-wrap items-center gap-2">
        {list.search && (
          <Input type="search" aria-label={tr('Search this list')} placeholder={list.search} className="w-full max-w-xs bg-card" value={typed} onChange={(e) => setTyped(e.target.value)} />
        )}
        <span className="flex-1" />
        {preferences.view === 'table' && (
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="outline" />}>
              <Columns3Icon />{tr('Columns')}</DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuGroup>
                <DropdownMenuLabel>{tr('Show columns')}</DropdownMenuLabel>
                {list.columns.filter((c) => !c.always).map((c) => (
                  <DropdownMenuCheckboxItem
                    key={c.id}
                    checked={visibility[c.id]}
                    closeOnClick={false}
                    onCheckedChange={(yes) =>
                      prefer({ hidden: yes ? preferences.hidden.filter((id) => id !== c.id) : [...preferences.hidden, c.id] })
                    }
                  >
                    {tr(c.label)}
                  </DropdownMenuCheckboxItem>
                ))}
              </DropdownMenuGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
        <div role="group" aria-label={tr('View')} className="flex rounded-lg border border-input bg-card p-0.5">
          {([['table', msg('Table view'), TableIcon], ['grid', msg('Grid view'), LayoutGridIcon]] as const).map(([view, label, Icon]) => (
            <Button key={view} variant={preferences.view === view ? 'secondary' : 'ghost'} size="icon-sm" aria-label={tr(label)} aria-pressed={preferences.view === view} onClick={() => prefer({ view })}>
              <Icon />
            </Button>
          ))}
        </div>
      </div>

      {selected.length > 0 && (
        <div role="region" aria-label={tr('Selected rows')} className="flex flex-wrap items-center gap-2 rounded-lg border bg-accent px-3 py-2 text-sm">
          <strong>{tr('{count} selected', { count: selected.length })}</strong>
          {bulk.map((action) => {
            const applies = rowsFor(action, selected).length
            return (
              <Button key={action.id} size="sm" variant={action.destructive ? 'destructive' : 'outline'} disabled={busy || applies === 0} onClick={() => act(action, selected)}>
                {action.icon && <action.icon />}
                {tr(action.label)}
                {applies > 0 && applies < selected.length && ` (${applies})`}
              </Button>
            )
          })}
          <Button size="sm" variant="ghost" onClick={() => tickAll(false)}>{tr('Clear')}</Button>
        </div>
      )}

      {query.isPending ? (
        <div role="status" aria-label={tr('Loading')} className="grid gap-2">
          {[0, 1, 2, 3].map((n) => <Skeleton key={n} className="h-10" />)}
        </div>
      ) : rows.length === 0 ? (
        !query.error && (
          <Empty className="border bg-card">
            <EmptyHeader>
              <EmptyTitle>{narrowed ? tr('Nothing matches') : list.empty}</EmptyTitle>
              {narrowed && <EmptyDescription>{tr('Change the search or the filters.')}</EmptyDescription>}
            </EmptyHeader>
            {narrowed && (
              <Button variant="outline" onClick={() => { setTyped(''); change({ q: '', ...Object.fromEntries((list.filters ?? []).map((f) => [f.name, ''])) }) }}>{tr('Clear search and filters')}</Button>
            )}
          </Empty>
        )
      ) : preferences.view === 'table' ? (
        <div className={cn('overflow-x-auto rounded-xl border bg-card', query.isPlaceholderData && 'opacity-60')}>
          <Table>
            <TableHeader>
              <TableRow>
                {bulk.length > 0 && (
                  <TableHead className="w-10">
                    <Checkbox aria-label={tr('Select all on this page')} checked={allTicked} indeterminate={!allTicked && selected.length > 0} disabled={selectable.length === 0} onCheckedChange={tickAll} />
                  </TableHead>
                )}
                <TableHead className="w-14">{tr('S.No')}</TableHead>
                {shown.map((c) => <Heading key={c.id} column={c} sort={sort} onSort={(next) => change({ sort: next === list.defaultSort ? '' : next })} />)}
                {list.actions && <TableHead className="w-16 text-right">{tr('Actions')}</TableHead>}
              </TableRow>
            </TableHeader>
            <TableBody>
              {table.getRowModel().rows.map((row, index) => (
                <TableRow key={row.id} data-state={row.getIsSelected() ? 'selected' : undefined}>
                  {bulk.length > 0 && <TableCell>{tick(row)}</TableCell>}
                  <TableCell className="text-muted-foreground tabular-nums">{serial(index)}</TableCell>
                  {/* Called, not mounted as components: a list's definition may be made anew at any render, and what is
                      on screen must stay, or a click on it is lost. */}
                  {shown.map((c) => <TableCell key={c.id}>{c.cell(row.original)}</TableCell>)}
                  {list.actions && <TableCell className="text-right">{menu(row.original)}</TableCell>}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <ul className={cn('grid gap-3 sm:grid-cols-2 xl:grid-cols-3', query.isPlaceholderData && 'opacity-60')}>
          {table.getRowModel().rows.map((row, index) => (
            <li key={row.id}>
              <Card className={cn('h-full', row.getIsSelected() && 'ring-2 ring-ring')}>
                <CardContent className="grid gap-3">
                  <div className="flex items-start gap-2">
                    {bulk.length > 0 && <span className="pt-0.5">{tick(row)}</span>}
                    <span className="text-muted-foreground tabular-nums">{serial(index)}.</span>
                    <div className="min-w-0 flex-1 font-medium break-words">{list.columns.filter((c) => c.always).map((c) => <div key={c.id}>{c.cell(row.original)}</div>)}</div>
                    {list.actions && menu(row.original)}
                  </div>
                  <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
                    {shown.filter((c) => !c.always).map((c) => (
                      <div key={c.id} className="contents">
                        <dt className="text-muted-foreground">{tr(c.label)}</dt>
                        <dd>{c.cell(row.original)}</dd>
                      </div>
                    ))}
                  </dl>
                </CardContent>
              </Card>
            </li>
          ))}
        </ul>
      )}

      {query.data && total > 0 && (
        <nav aria-label={tr('Pagination')} className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
          <span className="text-muted-foreground">
            {rows.length > 0 && tr('{value}–{value2} of ', { value: serial(0), value2: serial(rows.length - 1) })}
            {count(total, 'result')}
          </span>
          <span className="flex-1" />
          <label className="flex items-center gap-2">{tr('Page size')}<SelectOne label={tr('Page size')} size="sm" value={String(preferences.pageSize)} options={PAGE_SIZES.map((n) => ({ value: String(n), label: String(n) }))} onChange={(size) => { prefer({ pageSize: Number(size) }); change({ page: '1' }) }} />
          </label>
          <span>{tr('Page {value} of {pages}', { value: Math.min(page, pages), pages })}</span>
          <div className="flex gap-1">
            <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => change({ page: String(page - 1) })}>{tr('Previous')}</Button>
            <Button variant="outline" size="sm" disabled={page >= pages} onClick={() => change({ page: String(page + 1) })}>{tr('Next')}</Button>
          </div>
        </nav>
      )}

      {list.filters && (
        <Sheet open={filtering} onOpenChange={setFiltering}>
          <SheetContent>
            <SheetHeader>
              <SheetTitle>{tr('Filters')}</SheetTitle>
              <SheetDescription>{tr('The list changes as you choose.')}</SheetDescription>
            </SheetHeader>
            <div className="grid gap-4 px-4">
              {list.filters.map((f) => (
                <label key={f.name} className="grid gap-1.5 text-sm font-medium">
                  {tr(f.label)}
                  <SelectOne label={tr(f.label)} value={filters[f.name] ?? ''} options={[{ value: '', label: tr('Any') }, ...f.options]} onChange={(value) => change({ [f.name]: value })} />
                </label>
              ))}
            </div>
            <SheetFooter>
              <Button onClick={() => setFiltering(false)}>{tr('Done')}</Button>
              <Button variant="outline" disabled={filterCount === 0} onClick={() => change(Object.fromEntries(list.filters!.map((f) => [f.name, ''])))}>{tr('Clear filters')}</Button>
            </SheetFooter>
          </SheetContent>
        </Sheet>
      )}
      {children}
    </>
  )
}

function Heading<T>({ column, sort, onSort }: { column: Column<T>; sort: string; onSort: (sort: string) => void }) {
  if (!column.sortable) return <TableHead>{tr(column.label)}</TableHead>
  const up = sort === column.id
  const down = sort === `-${column.id}`
  const Icon = up ? ArrowUpIcon : down ? ArrowDownIcon : ChevronsUpDownIcon
  return (
    <TableHead aria-sort={up ? 'ascending' : down ? 'descending' : 'none'}>
      <Button variant="ghost" size="sm" className="-ml-2.5" onClick={() => onSort(up ? `-${column.id}` : column.id)}>
        {tr(column.label)}
        <Icon className={cn(!up && !down && 'opacity-40')} aria-hidden />
      </Button>
    </TableHead>
  )
}

/** The menu of what can be done to one row, for any table. */
export function RowMenu<T>({ row, name, actions, busy, onPick }: {
  row: T
  name: string
  actions: Action<T>[]
  busy: boolean
  onPick: (action: Action<T>) => void
}) {
  const offered = actions.filter((a) => a.available?.(row) ?? true)
  if (offered.length === 0) return <span className="text-muted-foreground">—</span>
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label={tr('Actions for {name}', { name })} disabled={busy} />}>
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-52">
        {offered.map((action) => (
          <DropdownMenuItem key={action.id} variant={action.destructive ? 'destructive' : 'default'} onClick={() => onPick(action)}>
            {action.icon && <action.icon />}
            {action.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
