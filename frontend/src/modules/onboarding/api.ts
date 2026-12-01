// The requests about the getting-started checklists.
import { request } from '@/api/client'
import { id } from '@/api/query'

import * as s from './schema'

export const onboardingApi = {
  mine: () => request('GET', '/onboarding', s.checklist),
  dismissMine: () => request('POST', '/onboarding/dismiss', null),
  team: (teamId: string) => request('GET', `/teams/${id(teamId)}/onboarding`, s.checklist),
  dismissTeam: (teamId: string) => request('POST', `/teams/${id(teamId)}/onboarding/dismiss`, null),
}
