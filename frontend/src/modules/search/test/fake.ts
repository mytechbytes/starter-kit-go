// Search as the server answers it: everything of a kind with the platform's permission, and otherwise what is in the
// teams where the person holds the team's permission.
import { type Route, finders, ok } from '@/test/fake-api/kit'
import { held } from '@/test/fake-api/teams'

import type { SearchResults } from '../schema'

export function reset() {}

export const routes: Route[] = [
  ['GET', '/search', (context) => {
    const { db, me, request } = context
    const self = me()
    const words = String(request.query?.q ?? '').trim().toLowerCase()
    if (words.length < 2) return ok({ people: [], teams: [] })
    const platform = db.roles.find((r) => r.id === self.roleId)?.permissions ?? []
    const holding = (permission: string) => db.teams.filter((t) => held(t, self.id).includes(permission))
    const matches = (...texts: (string | null)[]) => texts.some((text) => text?.toLowerCase().includes(words))
    const nameOf = (id: string) => db.users.find((u) => u.id === id)?.name ?? ''

    const everyone = platform.includes('platform:users.user.read')
    const members = holding('team:members.member.read')
    const people = db.users.flatMap((u): SearchResults['people'] => {
      if (everyone) {
        return matches(u.name, u.email, u.phone) ? [{ id: u.id, name: u.name, email: u.email, phone: u.phone ?? '', teamId: null, memberId: null, teamName: '' }] : []
      }
      const team = members.find((t) => t.members.some((m) => m.userId === u.id && m.status !== 'removed'))
      const member = team?.members.find((m) => m.userId === u.id)
      return team && member && matches(u.name, u.email)
        ? [{ id: u.id, name: u.name, email: u.email, phone: '', teamId: team.id, memberId: member.id, teamName: team.name }]
        : []
    })

    const allTeams = platform.includes('platform:teams.team.read')
    const teams = (allTeams ? db.teams : holding('team:teams.team.read'))
      .filter((t) => matches(t.name, ...(allTeams ? [nameOf(t.ownerId)] : [])))
      .map((t) => ({ id: t.id, name: t.name, ownerName: nameOf(t.ownerId), personal: t.isPersonal, archived: !!t.archivedAt, administration: allTeams }))

    // What further parts find, each by its own rules.
    const more = Object.fromEntries(Object.entries(finders).map(([key, find]) => [key, find(context)]))
    return ok({ people: people.slice(0, 5), teams: teams.slice(0, 5), ...more })
  }],
]
