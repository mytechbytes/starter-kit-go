// Finding a page from anywhere, by click or ⌘K / Ctrl+K, among those given.
import { SearchIcon } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import type { Page } from '@/app.config'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

export function GlobalSearch({ results }: { results: Page[] }) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [text, setText] = useState('')
  const [at, setAt] = useState(0)
  const found = results.filter((r) => r.label.toLowerCase().includes(text.trim().toLowerCase()))
  const chosen = Math.min(at, found.length - 1)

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
      setAt(0)
    }
  }, [open])

  const go = (page: Page) => {
    setOpen(false)
    navigate(page.to)
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="flex h-10 w-full max-w-lg min-w-0 items-center gap-3 rounded-xl border bg-muted/60 px-3 text-left text-sm text-muted-foreground hover:bg-muted"
        aria-label="Search"
      >
        <SearchIcon className="size-4 shrink-0" aria-hidden />
        <span className="flex-1 truncate">Search pages and actions…</span>
        <kbd className="hidden rounded-md border bg-card px-1.5 py-0.5 font-sans text-xs sm:inline">⌘ K</kbd>
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="top-24 translate-y-0 sm:max-w-md" showCloseButton={false}>
          <DialogHeader className="sr-only">
            <DialogTitle>Search</DialogTitle>
            <DialogDescription>Type to find a page, then press Enter.</DialogDescription>
          </DialogHeader>
          <Input
            autoFocus
            role="combobox"
            aria-label="Find a page"
            aria-expanded="true"
            aria-controls="search-results"
            aria-activedescendant={chosen >= 0 ? `search-${chosen}` : undefined}
            placeholder="Find a page…"
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              setAt(0)
            }}
            onKeyDown={(e) => {
              if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                e.preventDefault()
                if (found.length) setAt((chosen + (e.key === 'ArrowDown' ? 1 : found.length - 1)) % found.length)
              }
              if (e.key === 'Enter' && found[chosen]) go(found[chosen])
            }}
          />
          <ul id="search-results" role="listbox" aria-label="Results" className="max-h-72 overflow-y-auto">
            {found.map((page, index) => (
              <li
                key={page.label}
                id={`search-${index}`}
                role="option"
                aria-selected={index === chosen}
                className={cn('flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2', index === chosen && 'bg-accent text-accent-foreground')}
                onPointerMove={() => setAt(index)}
                onClick={() => go(page)}
              >
                <page.icon className="size-4" aria-hidden />
                {page.label}
              </li>
            ))}
          </ul>
          {found.length === 0 && <p role="status" className="px-3 py-2 text-muted-foreground">Nothing found.</p>}
        </DialogContent>
      </Dialog>
    </>
  )
}
