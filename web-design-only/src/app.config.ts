// Everything that makes this template one application: its name, its menu, who is signed in. Start here.
import {
  BarChart3Icon, CalendarIcon, CirclePlusIcon, FileBarChartIcon, FolderPlusIcon, HouseIcon, ImagesIcon, LayersIcon,
  KeyRoundIcon, LibraryIcon, type LucideIcon, PaletteIcon, ReceiptTextIcon, SettingsIcon, ShieldCheckIcon, UserCogIcon, UsersIcon,
} from 'lucide-react'

export interface Page {
  label: string
  to: string
  icon: LucideIcon
  /** Shown only to people who have it. */
  permission?: string
}

/** A heading in the menu that opens to show its pages. */
export interface PageGroup {
  label: string
  icon: LucideIcon
  pages: Page[]
}

export const isGroup = (item: Page | PageGroup): item is PageGroup => 'pages' in item

export const app = {
  name: 'Acme Media',
  tagline: 'Discover • License • Share',
  logo: LayersIcon,

  /** The menu. A page without a screen of its own in routes.tsx shows a placeholder. */
  menu: [
    { label: 'Dashboard', to: '/', icon: HouseIcon, permission: 'dashboard.view' },
    { label: 'Assets', to: '/assets', icon: ImagesIcon },
    { label: 'Events', to: '/events', icon: CalendarIcon },
    { label: 'Collections', to: '/collections', icon: LibraryIcon },
    { label: 'Orders', to: '/orders', icon: ReceiptTextIcon },
    { label: 'Analytics', to: '/analytics', icon: BarChart3Icon },
    { label: 'Settings', to: '/settings', icon: SettingsIcon },
    {
      label: 'Administration',
      icon: UserCogIcon,
      pages: [
        { label: 'Users', to: '/users', icon: UsersIcon, permission: 'users.view' },
        { label: 'Roles', to: '/roles', icon: ShieldCheckIcon, permission: 'roles.view' },
        { label: 'Permissions', to: '/roles/permissions', icon: KeyRoundIcon, permission: 'roles.view' },
        { label: 'Theme', to: '/theme', icon: PaletteIcon },
      ],
    },
  ] as (Page | PageGroup)[],

  shortcuts: [
    { label: 'Add user', to: '/users/new', icon: CirclePlusIcon, permission: 'users.create' },
    { label: 'Create collection', to: '/collections', icon: FolderPlusIcon },
    { label: 'View reports', to: '/analytics', icon: FileBarChartIcon },
  ] as Page[],

  /** The card under the menu; null for none. */
  promo: { title: 'Grow your business', link: { label: 'View insights', to: '/analytics' } } as
    | { title: string; link: { label: string; to: string } }
    | null,
}

/** Every page of the menu and shortcuts, once each. */
export const allPages: Page[] = [...app.menu.flatMap((item) => (isGroup(item) ? item.pages : [item]))]

/** The menu, shortcuts and search as one person sees them. A group with nothing to show goes too. */
export function visibleTo(can: (permission?: string) => boolean) {
  const menu = app.menu.flatMap<Page | PageGroup>((item) => {
    if (!isGroup(item)) return can(item.permission) ? [item] : []
    const pages = item.pages.filter((p) => can(p.permission))
    return pages.length ? [{ ...item, pages }] : []
  })
  return { menu, shortcuts: app.shortcuts.filter((p) => can(p.permission)), pages: menu.flatMap((item) => (isGroup(item) ? item.pages : [item])) }
}
