// Sections of one page, each with its own address.
import { Link } from 'react-router-dom'

export interface Tab {
  id: string
  label: string
}

export function TabLinks({ label, tabs, current, to }: { label: string; tabs: Tab[]; current: string; to: (id: string) => string }) {
  return (
    <nav aria-label={label} className="flex gap-1 overflow-x-auto border-b bg-muted/40 px-2 md:px-4">
      {tabs.map((tab) => (
        <Link
          key={tab.id}
          to={to(tab.id)}
          replace
          aria-current={tab.id === current ? 'page' : undefined}
          className="relative px-3 py-4 text-sm font-medium whitespace-nowrap text-muted-foreground after:absolute after:inset-x-3 after:bottom-0 after:h-0.5 after:rounded-full hover:text-foreground aria-[current=page]:text-foreground aria-[current=page]:after:bg-primary"
        >
          {tab.label}
        </Link>
      ))}
    </nav>
  )
}
