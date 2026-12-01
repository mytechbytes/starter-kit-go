// What an optional module may add to the application (docs/MODULES.md). A module says what it adds in
// src/modules/<name>/module.tsx; the core knows only the places below, never a module by name. A description loads no
// screen of its own accord (use lazy), so that screens are still fetched when first opened.
import type { LucideIcon } from 'lucide-react'
import type { ComponentType, ReactNode } from 'react'

import type { AdminTeam } from '@/api/schema'
import type { Page, PageGroup } from '@/app.config'
import type { Screen } from '@/app/router/routes'
import type { SettingsSection } from '@/components/app/settings-layout'

/** A page of the menu. */
export interface MenuPage {
  /** The id of the heading it goes under. */
  group: string
  /** The address of the page it goes in front of; it goes at the end if that one is not there. */
  before?: string
  page: Page
}

/** Something said above every page. */
export interface Notice {
  /** Lower ones are said first. */
  order: number
  Show: ComponentType
  /** Said on the sign-in screens too, where nobody is signed in. */
  signIn?: boolean
}

/** A tab of a team's pages, whose address is the team's followed by the tab's id. */
export interface TeamTab {
  id: string
  label: string
  /** The flag that must be on. */
  feature?: string
  /** Whether someone holding these permissions in the team sees it. */
  shown: (held: (permission: string) => boolean) => boolean
}

/** Something added to one of the core's pages. */
export interface Panel {
  place: 'dashboard' | 'dashboard-figures' | 'dashboard-charts' | 'profile' | 'team'
  /** teamId is the team's on a team's page, and empty elsewhere; data is what the page itself has read, if it passes it. */
  Show: ComponentType<{ teamId: string; data?: unknown }>
}

/** One of the account settings, before the section it names. */
export interface AddedSection {
  before: string
  section: SettingsSection & { screen: () => ReactNode; permission?: string; feature?: string }
}

/** A thing a search can find, of the choices it offers. */
export interface SearchChoice {
  key: string
  to: string
  icon: LucideIcon
  title: string
  detail?: string
}

/** A further kind of record a search finds: the answer holds it under key. */
export interface SearchKind {
  key: string
  heading: string
  choices: (records: unknown) => SearchChoice[]
}

/** Something more that administrators see of a team: a column of the list, and a few words on the team's page. */
export interface TeamFact {
  id: string
  label: string
  cell: (team: AdminTeam) => string
  summary: (team: AdminTeam) => string
}

/** Words for names the server sends, by the name. */
export interface Names {
  auditCategories?: Record<string, string>
  notificationCategories?: Record<string, string>
  teamEvents?: Record<string, string>
}

export interface AppModule {
  /** As the server names it, and as its folder is named. */
  name: string
  screens?: Screen[]
  menu?: MenuPage[]
  /** Headings of its own in the menu, after the core's. */
  menuGroups?: PageGroup[]
  settingsSections?: AddedSection[]
  searchKinds?: SearchKind[]
  teamFacts?: TeamFact[]
  names?: Names
  notices?: Notice[]
  panels?: Panel[]
  teamTabs?: TeamTab[]
  /** In the bar above every page; it is given the pages this person may open. */
  TopBar?: ComponentType<{ pages: Page[] }>
}

export const defineModule = (module: AppModule) => module
