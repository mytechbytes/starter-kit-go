// Which features administrators have left switched on. The server refuses what is off; the screens only stop offering it.
import { useQuery } from '@tanstack/react-query'

import { featuresApi } from '@/api'

/** The built-in features the screens ask about, as the server names them. */
export const feature = { teamCreation: 'team_creation' } as const

export const featuresKey = ['features']

export const useFeatures = () => useQuery({ queryKey: featuresKey, queryFn: featuresApi.states, staleTime: 60_000 })

/**
 * Answers whether a feature is on; always, where none is named. Until it is known, a feature counts as off, so that
 * nothing appears only to vanish. If it cannot be asked, as on: the server has the last word.
 */
export function useFeatureCheck() {
  const { data, error } = useFeatures()
  return (key?: string) => key === undefined || (data ? data[key] === true : error !== null)
}

/** Whether one feature is on: `useFeature('checkout.new')` for a flag an administrator added. */
export const useFeature = (key: string) => useFeatureCheck()(key)

/**
 * Whether a flag is on for one team. A flag meant for some teams only is off for `useFeature`, which asks for no team:
 * ask with this one where there is a team.
 */
export function useTeamFeature(teamId: string, key: string) {
  const { data } = useQuery({ queryKey: [...featuresKey, 'team', teamId], queryFn: () => featuresApi.ofTeam(teamId), staleTime: 60_000, enabled: teamId !== '' })
  return data?.[key] === true
}
