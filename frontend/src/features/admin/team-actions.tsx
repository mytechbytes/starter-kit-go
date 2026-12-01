// What administrators can do to any team. Personal teams stay as long as their person does.
import { ArchiveIcon, ArchiveRestoreIcon, Trash2Icon } from 'lucide-react'

import { type AdminTeam, allTeamsApi } from '@/api'
import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import type { Action } from '@/components/app/actions'
import { Status } from '@/components/app/page'
import { tr } from '@/lib/i18n'

export const allTeamsKey = 'all-teams'

export function TeamStanding({ team }: { team: AdminTeam }) {
  if (team.archivedAt) return <Status tone="plain">{tr('Archived')}</Status>
  return team.isPersonal ? <Status tone="info">{tr('Personal')}</Status> : <Status tone="good">{tr('Active')}</Status>
}

export function useTeamAdminActions(): Action<AdminTeam>[] {
  const can = useCan()
  const actions: (Action<AdminTeam> & { needs: string })[] = [
    {
      needs: may.updateAllTeams,
      id: 'archive',
      label: tr('Archive'),
      icon: ArchiveIcon,
      available: (t) => !t.isPersonal && !t.archivedAt,
      confirm: ([t]) => ({ title: tr('Archive {name}?', { name: t.name }), description: tr('Members can look and change nothing. Its plan ends. The owner is told.'), action: tr('Archive') }),
      run: ([t]) => allTeamsApi.archive(t.id),
      done: ([t]) => tr('Archived {name}.', { name: t.name }),
    },
    {
      needs: may.updateAllTeams,
      id: 'restore',
      label: tr('Restore'),
      icon: ArchiveRestoreIcon,
      available: (t) => !t.isPersonal && t.archivedAt !== null,
      run: ([t]) => allTeamsApi.restore(t.id),
      done: ([t]) => tr('Restored {name}.', { name: t.name }),
    },
    {
      needs: may.deleteAllTeams,
      id: 'delete',
      label: tr('Delete'),
      icon: Trash2Icon,
      destructive: true,
      available: (t) => !t.isPersonal,
      confirm: ([t]) => ({ title: tr('Delete {name}?', { name: t.name }), description: tr('Members lose it at once, and this cannot be undone. Invoices are kept. The owner is told.'), action: tr('Delete') }),
      run: ([t]) => allTeamsApi.remove(t.id),
      done: ([t]) => tr('Deleted {name}.', { name: t.name }),
    },
  ]
  return actions.filter((a) => can(a.needs))
}
