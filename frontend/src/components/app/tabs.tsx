// Sections of one page, each with its own address.
import { useEffect, useRef } from 'react'
import { Link } from 'react-router-dom'

import { tr } from '@/lib/i18n'

export interface Tab {
  id: string
  label: string
}

export function TabLinks({ label, tabs, current, to }: { label: string; tabs: Tab[]; current: string; to: (id: string) => string }) {
  // On a narrow screen the row scrolls: the section being read is brought into view.
  const row = useRef<HTMLElement>(null)
  useEffect(() => {
    const bar = row.current
    const tab = bar?.querySelector('[aria-current="page"]')
    if (!bar || !tab) return
    const within = bar.getBoundingClientRect()
    const found = tab.getBoundingClientRect()
    if (found.right > within.right) bar.scrollLeft += Math.ceil(found.right - within.right)
    else if (found.left < within.left) bar.scrollLeft -= Math.ceil(within.left - found.left)
  }, [current, tabs.length, label])
  return (
    <nav ref={row} aria-label={label} className="flex gap-1 overflow-x-auto border-b bg-muted/40 px-2 md:px-4">
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          to={to(tab.id)}
          replace
          aria-current={tab.id === current ? 'page' : undefined}
          className="relative px-3 py-4 text-sm font-medium whitespace-nowrap text-muted-foreground after:absolute after:inset-x-3 after:bottom-0 after:h-0.5 after:rounded-full hover:text-foreground aria-[current=page]:text-foreground aria-[current=page]:after:bg-primary"
        >
          {tr(tab.label)}
        </Link>
      ))}
    </nav>
  )
}
