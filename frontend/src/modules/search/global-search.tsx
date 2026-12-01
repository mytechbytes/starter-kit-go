// Finding a page, a person, a team or an invoice from anywhere, by click or ⌘K / Ctrl+K. Pages are among those given;
// records are asked of the server, which answers only with what this person could open.
import { useQuery } from '@tanstack/react-query'
import { SearchIcon, UserIcon, UsersRoundIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import type { Page } from '@/app.config'
import { SEARCH_AFTER_MS } from '@/components/app/list-state'
import { Problem } from '@/components/app/page'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { messageOf } from '@/lib/format'
import { msg, tr } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { searchApi } from './api'
import type { SearchResults } from './schema'
import type { SearchChoice } from '@/core/module'
import { added, once, useModuleCheck } from '@/core/modules'

/** The fewest characters the server searches records for. */
const FEWEST = 2

type Choice = SearchChoice

/** What modules find beside people and teams. */
const kinds = once(() => added('searchKinds'))

function recordsOf(results: SearchResults, has: (module: string) => boolean): [string, Choice[]][] {
  const { people, teams } = results

  return [
    [msg('People'), people.map((p) => ({
      key: `person-${p.id}`,
      to: p.teamId ? `/teams/${p.teamId}/members/${p.memberId}` : `/users/${p.id}`,
      icon: UserIcon,
      title: p.name,
      detail: [p.email || p.phone, p.teamName].filter(Boolean).join(' · '),
    }))],
    [msg('Teams'), teams.map((t) => ({
      key: `team-${t.id}`,
      to: t.administration ? `/admin/teams/${t.id}` : `/teams/${t.id}`,
      icon: UsersRoundIcon,
      title: t.name,
      detail: [t.ownerName, t.archived ? tr('Archived') : ''].filter(Boolean).join(' · '),
    }))],
    ...kinds().filter((kind) => has(kind.module)).map((kind): [string, Choice[]] => [kind.heading, kind.choices((results as Record<string, unknown>)[kind.key])]),
  ]
}

export function GlobalSearch({ pages: results }: { pages: Page[] }) {
  const navigate = useNavigate()
  const { has } = useModuleCheck()
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  const [asked, setAsked] = useState('')
  const [at, setAt] = useState(0)
  const words = text.trim()
  const enough = [...words].length >= FEWEST

  // Records are asked for once typing pauses, and shown only while they answer what is typed.
  useEffect(() => {
    const timer = setTimeout(() => setAsked(words), SEARCH_AFTER_MS)
    return () => clearTimeout(timer)
  }, [words])
  const search = useQuery({
    queryKey: ['search', asked],
    queryFn: () => searchApi.find(asked),
    enabled: open && enough && asked === words,
    staleTime: 10_000,
    retry: false,
  })
  const current = enough && asked === words
  const records = current && search.data ? recordsOf(search.data, has) : []

  const pages: Choice[] = results
    .filter((r) => [r.label, tr(r.label)].some((label) => label.toLowerCase().includes(words.toLowerCase())))
    .map((r) => ({ key: `page-${r.label}`, to: r.to, icon: r.icon, title: tr(r.label) }))
  const groups = ([[msg('Pages'), pages], ...records] as [string, Choice[]][]).filter(([, choices]) => choices.length)
  const choices = groups.flatMap(([, some]) => some)
  const chosen = Math.min(at, choices.length - 1)
  const waiting = enough && (!current || search.isFetching)

  useEffect(() => {
    const listen = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setOpen((now) => !now)
      }
    }
    window.addEventListener('keydown', listen)
    return () => window.removeEventListener('keydown', listen)
  }, [])

  useEffect(() => {
    if (open) {
      setText('')
      setAsked('')
      setAt(0)
    }
  }, [open])

  useEffect(() => {
    document.getElementById(`search-${chosen}`)?.scrollIntoView?.({ block: 'nearest' })
  }, [chosen])

  const go = (choice: Choice) => {
    setOpen(false)
    navigate(choice.to)
  }

  let index = 0
  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-10 w-full max-w-lg min-w-0 items-center gap-3 rounded-xl border bg-muted/60 px-3 text-left text-sm text-muted-foreground hover:bg-muted"
      >
        <SearchIcon className="size-4 shrink-0" aria-hidden />
        <span className="flex-1 truncate">{tr('Search pages and records…')}</span>
        <kbd aria-hidden className="hidden rounded-md border bg-card px-1.5 py-0.5 font-sans text-xs sm:inline">⌘ K</kbd>
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="top-24 translate-y-0 sm:max-w-md" showCloseButton={false}>
          <DialogHeader className="sr-only">
            <DialogTitle>{tr('Search')}</DialogTitle>
            <DialogDescription>{tr('Type to find a page, a person, a team or an invoice, then press Enter.')}</DialogDescription>
          </DialogHeader>
          <Input
            autoFocus
            role="combobox"
            aria-label={tr('Find a page or record')}
            aria-expanded="true"
            aria-controls="search-results"
            aria-activedescendant={chosen >= 0 ? `search-${chosen}` : undefined}
            placeholder={tr('Find a page or record…')}
            maxLength={100}
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              setAt(0)
            }}
            onKeyDown={(e) => {
              if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                e.preventDefault()
                if (choices.length) setAt((chosen + (e.key === 'ArrowDown' ? 1 : choices.length - 1)) % choices.length)
              }
              if (e.key === 'Enter' && choices[chosen]) go(choices[chosen])
            }}
          />
          <div id="search-results" role="listbox" aria-label={tr('Results')} className="max-h-72 overflow-y-auto">
            {groups.map(([heading, some]) => (
              <div key={heading} role="group" aria-labelledby={`search-of-${heading}`}>
                <div id={`search-of-${heading}`} role="presentation" className="px-3 pt-2 pb-1 text-xs font-semibold text-muted-foreground">
                  {tr(heading)}
                </div>
                {some.map((choice) => {
                  const mine = index++
                  return (
                    <div
                      key={choice.key}
                      id={`search-${mine}`}
                      role="option"
                      aria-selected={mine === chosen}
                      className={cn('flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2', mine === chosen && 'bg-accent text-accent-foreground')}
                      onPointerMove={() => setAt(mine)}
                      onClick={() => go(choice)}
                    >
                      <choice.icon className="size-4 shrink-0" aria-hidden />
                      <span className="min-w-0">
                        <span className="block truncate">{choice.title}</span>
                        {choice.detail && <span className="block truncate text-xs">{choice.detail}</span>}
                      </span>
                    </div>
                  )
                })}
              </div>
            ))}
          </div>
          {current && search.error && <Problem>{messageOf(search.error)}</Problem>}
          {waiting && <p role="status" className="px-3 py-2 text-muted-foreground">{tr('Searching…')}</p>}
          {!waiting && !search.error && choices.length === 0 && <p role="status" className="px-3 py-2 text-muted-foreground">{tr('Nothing found.')}</p>}
        </DialogContent>
      </Dialog>
    </>
  )
}
