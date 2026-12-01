// What the screens of teams share: reading a team, switching to one, and how a membership's standing is shown.
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

import { type InvitationStatus, type MemberStatus, type TeamRole, teamsApi } from '@/api'
import { sessionKey } from '@/auth/session'
import { Status } from '@/components/app/page'
import type { Option } from '@/components/app/select-one'
import { messageOf } from '@/lib/format'
import { toast } from '@/lib/toast'
import { msg } from '@/lib/i18n'

export const teamsKey = ['teams']
/** The names of the lists of one team's people, which are cached under their own. */
export const memberList = (teamId: string) => `team-members:${teamId}`
export const invitationList = (teamId: string) => `team-invitations:${teamId}`

export const useTeam = (teamId: string) => useQuery({ queryKey: [...teamsKey, teamId], queryFn: () => teamsApi.get(teamId) })

export const useTeamRoles = (teamId: string, enabled = true) =>
  useQuery({ queryKey: [...teamsKey, teamId, 'roles'], queryFn: () => teamsApi.roles(teamId), enabled })

/** Every team of the signed-in person, archived ones included. */
export const useMyTeams = () =>
  useQuery({
    queryKey: [...teamsKey, 'mine'],
    queryFn: async () => (await teamsApi.list({ page: 1, pageSize: 100, sort: 'name', search: '', filters: {} })).items,
  })

/** After a change to a team or who is in it: teams and their lists are read again, and so is the session, which names them. */
export function useTeamsChanged() {
  const client = useQueryClient()
  return () =>
    Promise.all([
      client.invalidateQueries({ queryKey: sessionKey }),
      // "teams", "team-members:…" and "team-invitations:…".
      client.invalidateQueries({ predicate: (q) => String(q.queryKey[0]).startsWith('team') }),
    ])
}

/** Says why a dialog that waits for something did not open. */
export function useSayWhenItFails(wanted: boolean, error: unknown) {
  useEffect(() => {
    if (wanted && error) toast.error(messageOf(error))
  }, [wanted, error])
}

/** Chooses the team to work in. Resolves to whether it worked; a refusal is said. */
export function useSwitchTeam() {
  const client = useQueryClient()
  return async (teamId: string) => {
    try {
      const session = await teamsApi.switchTo(teamId)
      client.setQueryData(sessionKey, session)
      return true
    } catch (error) {
      toast.error(messageOf(error))
      await client.invalidateQueries({ queryKey: sessionKey })
      return false
    }
  }
}

const standing = {
  active: ['good', msg('Active')],
  suspended: ['bad', msg('Suspended')],
  removed: ['plain', msg('Removed')],
  invited: ['info', msg('Invited')],
  expired: ['warn', msg('Invitation expired')],
  pending: ['info', msg('Waiting')],
  accepted: ['good', msg('Accepted')],
  rejected: ['bad', msg('Declined')],
  cancelled: ['plain', msg('Cancelled')],
} as const

export function Standing({ status }: { status: MemberStatus | InvitationStatus }) {
  const [tone, label] = standing[status]
  return <Status tone={tone}>{label}</Status>
}

export const memberStatusOptions: Option[] = (['active', 'suspended', 'invited', 'expired', 'removed'] as const).map((value) => ({
  value,
  label: standing[value][1],
}))

export const invitationStatusOptions: Option[] = (['pending', 'expired', 'accepted', 'rejected', 'cancelled'] as const).map((value) => ({
  value,
  label: standing[value][1],
}))

/** The roles the signed-in person may give. */
export const roleOptions = (roles: TeamRole[]) => roles.filter((r) => r.assignable).map((r) => ({ value: r.id, label: r.name }))
