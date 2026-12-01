// The frame around every page: the menu at the side and the bar at the top.
import { ChevronDownIcon } from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import { Link, NavLink, useLocation } from 'react-router-dom'

import { type Page, type PageGroup, allPages, app, isGroup, visibleTo } from '@/app.config'
import { GlobalSearch } from '@/components/app/global-search'
import { Notifications } from '@/components/app/notifications'
import { UserMenu } from '@/components/app/user-menu'
import {
  Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent, SidebarGroupLabel, SidebarHeader, SidebarInset,
  SidebarMenu, SidebarMenuButton, SidebarMenuItem, SidebarMenuSub, SidebarMenuSubButton, SidebarMenuSubItem, SidebarProvider,
  SidebarSeparator, SidebarTrigger, useSidebar,
} from '@/components/ui/sidebar'
import { useCan } from '@/auth/session'
import { usePreferences } from '@/lib/preferences'

const covers = (pathname: string, to: string) => (to === '/' ? pathname === '/' : pathname === to || pathname.startsWith(`${to}/`))

/** The page of the menu an address belongs to: the closest one, so that /roles/permissions is not also "Roles". */
const within = (pathname: string, to: string) =>
  covers(pathname, to) && !allPages.some((p) => p.to.length > to.length && covers(pathname, p.to))

/** The current page: a soft blue band with a blue bar at the edge. */
const current =
  'relative h-10 gap-3 data-active:bg-sidebar-accent data-active:text-sidebar-accent-foreground data-active:before:absolute data-active:before:inset-y-1 data-active:before:left-0 data-active:before:w-1 data-active:before:rounded-r-full data-active:before:bg-sidebar-primary'

function Item({ page }: { page: Page }) {
  const { pathname } = useLocation()
  const active = within(pathname, page.to)
  return (
    <SidebarMenuItem>
      <SidebarMenuButton tooltip={page.label} isActive={active} className={current} render={<NavLink to={page.to} />}>
        <page.icon className={active ? undefined : 'text-neutral'} />
        <span>{page.label}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}

function Group({ group }: { group: PageGroup }) {
  const { pathname } = useLocation()
  const { state, setOpen: openSidebar } = useSidebar()
  const inside = group.pages.some((p) => within(pathname, p.to))
  const [chosen, setOpen] = useState<boolean | null>(null)
  const open = chosen ?? inside
  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        tooltip={group.label}
        className="h-10 gap-3"
        aria-expanded={open}
        onClick={() => {
          // A narrow sidebar has no room for the pages: widen it first.
          if (state === 'collapsed') openSidebar(true)
          setOpen(state === 'collapsed' ? true : !open)
        }}
      >
        <group.icon className="text-neutral" />
        <span>{group.label}</span>
        <ChevronDownIcon className={`ml-auto transition-transform ${open ? 'rotate-180' : ''}`} />
      </SidebarMenuButton>
      {open && (
        <SidebarMenuSub>
          {group.pages.map((page) => (
            <SidebarMenuSubItem key={page.to}>
              <SidebarMenuSubButton className="h-8" isActive={within(pathname, page.to)} render={<NavLink to={page.to} />}>
                <page.icon />
                <span>{page.label}</span>
              </SidebarMenuSubButton>
            </SidebarMenuSubItem>
          ))}
        </SidebarMenuSub>
      )}
    </SidebarMenuItem>
  )
}

/** On a phone the menu covers the page, so it closes once a page is chosen. */
function CloseOnArrival() {
  const { pathname } = useLocation()
  const { setOpenMobile } = useSidebar()
  useEffect(() => setOpenMobile(false), [pathname, setOpenMobile])
  return null
}

export function AppShell({ children }: { children: ReactNode }) {
  const open = usePreferences((state) => state.items['shell.sidebar'] !== false)
  const prefer = usePreferences((state) => state.set)

  const { menu, shortcuts, pages } = visibleTo(useCan())

  return (
    <SidebarProvider open={open} onOpenChange={(next) => prefer('shell.sidebar', next)}>
      <CloseOnArrival />
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <Link to="/" className="flex items-center gap-3 overflow-hidden rounded-md p-1 whitespace-nowrap">
            <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground">
              <app.logo className="size-4.5" aria-hidden />
            </span>
            <span className="grid group-data-[collapsible=icon]:hidden">
              <span className="font-bold tracking-tight text-foreground uppercase">{app.name}</span>
              <span className="text-xs text-muted-foreground">{app.tagline}</span>
            </span>
          </Link>
        </SidebarHeader>
        <SidebarContent>
          <SidebarGroup>
            <SidebarGroupContent>
              <nav aria-label="Main">
                <SidebarMenu className="gap-1">
                  {menu.map((item) => (isGroup(item) ? <Group key={item.label} group={item} /> : <Item key={item.to} page={item} />))}
                </SidebarMenu>
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
          {shortcuts.length > 0 && (
            <>
              <SidebarSeparator />
              <SidebarGroup>
                <SidebarGroupLabel>Shortcuts</SidebarGroupLabel>
                <SidebarGroupContent>
                  <SidebarMenu>
                    {shortcuts.map((s) => (
                      <SidebarMenuItem key={s.label}>
                        <SidebarMenuButton tooltip={s.label} className="gap-3" render={<Link to={s.to} />}>
                          <s.icon className="text-neutral" />
                          <span>{s.label}</span>
                        </SidebarMenuButton>
                      </SidebarMenuItem>
                    ))}
                  </SidebarMenu>
                </SidebarGroupContent>
              </SidebarGroup>
            </>
          )}
        </SidebarContent>
        {app.promo && (
          <SidebarFooter className="group-data-[collapsible=icon]:hidden">
            <div className="rounded-xl bg-linear-to-br from-primary-soft to-success-soft p-4">
              <p className="max-w-36 leading-snug font-semibold">{app.promo.title}</p>
              <Link to={app.promo.link.to} className="mt-2 inline-block text-sm font-medium text-primary-strong hover:underline">
                {app.promo.link.label} →
              </Link>
            </div>
          </SidebarFooter>
        )}
      </Sidebar>
      <SidebarInset className="min-w-0 bg-background">
        <header className="sticky top-0 z-20 flex h-16 items-center gap-2 border-b bg-card/95 px-3 backdrop-blur md:px-6">
          <SidebarTrigger />
          <GlobalSearch results={[...pages, ...shortcuts]} />
          <span className="flex-1" />
          <Notifications />
          <UserMenu />
        </header>
        <div className="mx-auto flex w-full max-w-[90rem] flex-col gap-4 p-4 md:p-6">{children}</div>
      </SidebarInset>
    </SidebarProvider>
  )
}
