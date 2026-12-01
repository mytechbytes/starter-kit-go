// Everything that makes this template one application: its name, its menu, who is signed in. Start here.
import {
  CirclePlusIcon, HouseIcon, KeyRoundIcon, LanguagesIcon, LayersIcon, MailIcon, PaletteIcon, SendIcon, ScrollTextIcon, SettingsIcon, ShieldCheckIcon, ToggleRightIcon, UserCogIcon, UsersIcon, UsersRoundIcon, type LucideIcon,
} from 'lucide-react'

import { may } from '@/auth/permissions'
import { added, once } from '@/core/modules'
import { msg } from '@/lib/i18n'

export interface Page {
  label: string
  to: string
  icon: LucideIcon
  /** Shown only to people who have it. */
  permission?: string
  /** Shown only while it is switched on. */
  feature?: string
  /** The module it is part of, which the server must have too. */
  module?: string
}

/** A heading in the menu that opens to show its pages. */
export interface PageGroup {
  /** What modules call it to put their pages under it. */
  id: string
  label: string
  icon: LucideIcon
  pages: Page[]
}

export const isGroup = (item: Page | PageGroup): item is PageGroup => 'pages' in item

export const app = {
  name: 'Starter Kit',
  tagline: msg('Your SaaS foundation'),
  logo: LayersIcon,

  /** The menu. A page without a screen of its own in routes.tsx shows a placeholder. */
  menu: [
    { label: msg('Dashboard'), to: '/', icon: HouseIcon, permission: may.viewDashboard },
    { label: msg('Settings'), to: '/settings', icon: SettingsIcon },
    {
      id: 'administration',
      label: msg('Administration'),
      icon: UserCogIcon,
      pages: [
        { label: msg('Users'), to: '/users', icon: UsersIcon, permission: may.viewUsers },
        { label: msg('Teams'), to: '/admin/teams', icon: UsersRoundIcon, permission: may.viewAllTeams },
        { label: msg('Roles'), to: '/roles', icon: ShieldCheckIcon, permission: may.viewRoles },
        { label: msg('Permissions'), to: '/roles/permissions', icon: KeyRoundIcon, permission: may.viewPermissions },
        { label: msg('Audit log'), to: '/admin/audit', icon: ScrollTextIcon, permission: may.viewAudit },
        { label: msg('Templates'), to: '/admin/templates', icon: MailIcon, permission: may.viewTemplates },
        { label: msg('Sent messages'), to: '/admin/messages', icon: SendIcon, permission: may.viewDeliveries },
        { label: msg('Feature flags'), to: '/admin/features', icon: ToggleRightIcon, permission: may.viewFeatures },
        { label: msg('Languages'), to: '/admin/translations', icon: LanguagesIcon, permission: may.viewTranslations },
        { label: msg('Theme'), to: '/theme', icon: PaletteIcon },
      ],
    },
  ] as (Page | PageGroup)[],

  shortcuts: [
    { label: msg('Add user'), to: '/users/new', icon: CirclePlusIcon, permission: may.createUsers },
  ] as Page[],

  /** The card under the menu; null for none. */
  promo: null as { title: string; link: { label: string; to: string } } | null,
}

/** The menu with each module's pages put in their places. */
export const menu = once((): (Page | PageGroup)[] => added('menu').reduce(
  (all, { group, before, page, module }) =>
    all.map((item) => {
      if (!isGroup(item) || item.id !== group) return item
      const at = item.pages.findIndex((p) => p.to === before)
      const pages = [...item.pages]
      pages.splice(at < 0 ? pages.length : at, 0, { ...page, module })
      return { ...item, pages }
    }),
  [
    ...app.menu,
    // A module's own headings, and their pages known as its.
    ...added('menuGroups').map(({ module, ...group }) => ({ ...group, pages: group.pages.map((page) => ({ ...page, module })) })),
  ] as (Page | PageGroup)[],
))

/** Every page of the menu and shortcuts, once each. */
export const allPages = once((): Page[] => menu().flatMap((item) => (isGroup(item) ? item.pages : [item])))

/** The menu, shortcuts and search as one person sees them. A group with nothing to show goes too. */
export function visibleTo(can: (permission?: string) => boolean, on: (feature?: string) => boolean, has: (module?: string) => boolean) {
  const shown = (page: Page) => can(page.permission) && on(page.feature) && has(page.module)
  const seen = menu().flatMap<Page | PageGroup>((item) => {
    if (!isGroup(item)) return shown(item) ? [item] : []
    const pages = item.pages.filter(shown)
    return pages.length ? [{ ...item, pages }] : []
  })
  return { menu: seen, shortcuts: app.shortcuts.filter(shown), pages: seen.flatMap((item) => (isGroup(item) ? item.pages : [item])) }
}
