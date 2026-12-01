// What every page of one team shares: reading the team named in the address, and the tabs above it.
import type { ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'

import type { TeamDetail } from '@/api'
import { useFeatureCheck } from '@/auth/features'
import { Forbidden } from '@/auth/guards'
import { teamMay } from '@/auth/permissions'
import { PageHeader, Problem } from '@/components/app/page'
import { TabLinks } from '@/components/app/tabs'
import { buttonVariants } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { added, once, useModuleCheck } from '@/core/modules'
import { useTeam } from '@/features/teams/model'
import { messageOf } from '@/lib/format'
import { tr } from '@/lib/i18n'

/** The core's tabs, and those modules add by their own names. */
export type TeamTab = 'overview' | 'members' | 'invitations' | 'roles' | (string & {})

const moduleTabs = once(() => added('teamTabs'))

export function TeamNav({ team, current }: { team: TeamDetail; current: TeamTab }) {
  const may = (permission: string) => team.permissions.includes(permission)
  const on = useFeatureCheck()
  const { has } = useModuleCheck()
  const tabs = [
    { id: 'overview', label: tr('Overview'), shown: true },
    { id: 'members', label: tr('Members'), shown: may(teamMay.viewMembers) },
    { id: 'invitations', label: tr('Invitations'), shown: may(teamMay.viewMembers) && !team.isPersonal },
    { id: 'roles', label: tr('Roles'), shown: may(teamMay.viewRoles) },
    ...moduleTabs().map((tab) => ({ id: tab.id, label: tr(tab.label), shown: has(tab.module) && on(tab.feature) && tab.shown(may) })),
  ].filter((tab) => tab.shown)
  return (
    <Card className="gap-0 py-0">
      <TabLinks label={tr('Team sections')} tabs={tabs} current={current} to={(id) => (id === 'overview' ? `/teams/${team.id}` : `/teams/${team.id}/${id}`)} />
    </Card>
  )
}

/** The team in the address. `needs` is the permission the page asks for in that team; of several, any one will do. */
export function WithTeam({ needs, children }: { needs?: string | string[]; children: (team: TeamDetail) => ReactNode }) {
  const { teamId = '' } = useParams()
  const { data: team, error, refetch } = useTeam(teamId)
  if (!team) {
    return (
      <>
        <PageHeader title={tr('Team')} back={{ to: '/settings/teams', label: tr('Your teams') }} />
        {error ? (
          <>
            <Problem retry={() => void refetch()}>{messageOf(error)}</Problem>
            <Link to="/settings/teams" className={buttonVariants({ variant: 'outline', className: 'justify-self-start' })}>{tr('See your teams')}</Link>
          </>
        ) : (
          <Skeleton className="h-96" />
        )}
      </>
    )
  }
  if (needs && ![needs].flat().some((p) => team.permissions.includes(p))) return <Forbidden />
  // Another team's page starts afresh: nothing typed or ticked is carried over.
  return <div key={team.id} className="contents">{children(team)}</div>
}
