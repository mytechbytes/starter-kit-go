// What can be done to a member or an invitation. Used by the list and by a member's own page. Each needs a permission
// in this team; the server is what enforces it.
import { MailIcon, PauseIcon, PlayIcon, ShieldIcon, UserMinusIcon, XIcon } from 'lucide-react'

import { type TeamDetail, type TeamPerson, teamsApi } from '@/api'
import { teamMay } from '@/auth/permissions'
import type { Action } from '@/components/app/actions'
import { useTeamsChanged } from '@/features/teams/model'
import { tr } from '@/lib/i18n'

/** What to call someone: their name, or the address they were invited at. */
export const calledBy = (person: TeamPerson) => person.name || person.email || tr('this person')

export function usePersonActions(team: TeamDetail, onChangeRole: (person: TeamPerson) => void): Action<TeamPerson>[] {
  const changed = useTeamsChanged()
  const member = (p: TeamPerson) => p.kind === 'member' && p.manageable
  const waiting = (p: TeamPerson) => p.kind === 'invitation'
  /** Does one thing, then reads the team again: the number of members may have changed. */
  const then = (run: (p: TeamPerson) => Promise<unknown>) => async ([p]: TeamPerson[]) => {
    try {
      await run(p)
    } finally {
      await changed()
    }
  }
  const actions: (Action<TeamPerson> & { needs: string })[] = [
    {
      needs: teamMay.updateMembers,
      id: 'role',
      label: tr('Change role'),
      icon: ShieldIcon,
      available: member,
      run: ([p]) => onChangeRole(p),
    },
    {
      needs: teamMay.updateMembers,
      id: 'suspend',
      label: tr('Suspend'),
      icon: PauseIcon,
      available: (p) => member(p) && p.status === 'active',
      confirm: ([p]) => ({
        title: tr('Suspend {value}?', { value: calledBy(p) }),
        description: tr('They cannot use this team until reactivated. Invitations they sent are cancelled.'),
        action: tr('Suspend'),
      }),
      run: then((p) => teamsApi.suspend(team.id, p.id)),
      done: ([p]) => tr('Suspended {value}.', { value: calledBy(p) }),
    },
    {
      needs: teamMay.updateMembers,
      id: 'reactivate',
      label: tr('Reactivate'),
      icon: PlayIcon,
      available: (p) => member(p) && p.status === 'suspended',
      run: then((p) => teamsApi.reactivate(team.id, p.id)),
      done: ([p]) => tr('Reactivated {value}.', { value: calledBy(p) }),
    },
    {
      needs: teamMay.removeMembers,
      id: 'remove',
      label: tr('Remove'),
      icon: UserMinusIcon,
      destructive: true,
      available: member,
      confirm: ([p]) => ({
        title: tr('Remove {value}?', { value: calledBy(p) }),
        description: tr('They leave {name}. Their account is not changed.', { name: team.name }),
        action: tr('Remove'),
      }),
      run: then((p) => teamsApi.removeMember(team.id, p.id)),
      done: ([p]) => tr('Removed {value}.', { value: calledBy(p) }),
    },
    {
      needs: teamMay.invite,
      id: 'resend',
      label: tr('Send again'),
      icon: MailIcon,
      available: waiting,
      run: then((p) => teamsApi.resend(team.id, p.id)),
      done: ([p]) => tr('Invitation sent to {value}.', { value: calledBy(p) }),
    },
    {
      needs: teamMay.invite,
      id: 'cancel',
      label: tr('Cancel invitation'),
      icon: XIcon,
      destructive: true,
      available: waiting,
      confirm: ([p]) => ({ title: tr('Cancel this invitation?'), description: tr('The link sent to {value} stops working.', { value: calledBy(p) }), action: tr('Cancel invitation') }),
      run: then((p) => teamsApi.cancel(team.id, p.id)),
      done: ([p]) => tr('Invitation to {value} cancelled.', { value: calledBy(p) }),
    },
  ]
  return actions.filter((a) => team.permissions.includes(a.needs))
}
