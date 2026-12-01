import { Navigate, useParams } from 'react-router-dom'

import { useFeatureCheck, useFeatures } from '@/auth/features'
import { may } from '@/auth/permissions'
import { PageHeader } from '@/components/app/page'
import { SettingsLayout, type SettingsSection } from '@/components/app/settings-layout'
import { Forbidden, Loading, SwitchedOff } from '@/auth/guards'
import { useCan } from '@/auth/session'
import { ExportSection } from '@/features/settings/other-sections'
import { WorkspaceSection } from '@/features/settings/workspace-section'
import { NotificationsSection } from '@/features/notifications/preferences-section'
import { ProfileSection } from '@/features/settings/profile-section'
import { DeleteSection, SecuritySection } from '@/features/settings/security-section'
import { TeamMembersSection } from '@/features/teams/members-section'
import { TeamsSection } from '@/features/teams/teams-section'
import { msg, tr } from '@/lib/i18n'
import { added, once, useModuleCheck } from '@/core/modules'

// A new section is a line here: its address, name, screen and, if not for everyone, a permission or a feature.
const core: (SettingsSection & { screen: () => React.ReactNode; permission?: string; feature?: string; module?: string })[] = [
  { id: 'profile', label: msg('My profile'), screen: () => <ProfileSection /> },
  { id: 'security', label: msg('Security'), screen: () => <SecuritySection /> },
  { id: 'teams', label: msg('Teams'), screen: () => <TeamsSection /> },
  { id: 'members', label: msg('Team members'), screen: () => <TeamMembersSection /> },
  { id: 'notifications', label: msg('Notifications'), screen: () => <NotificationsSection /> },
  { id: 'workspace', label: msg('Workspace'), screen: () => <WorkspaceSection />, permission: may.viewSettings },
  { id: 'export', label: msg('Data export'), screen: () => <ExportSection /> },
  { id: 'delete', label: msg('Delete account'), screen: () => <DeleteSection />, danger: true },
]

/** The core's sections with each module's put in their places. */
const allSections = once(() => added('settingsSections').reduce((all, { before, section, module }) => {
  const at = all.findIndex((s) => s.id === before)
  const put = at < 0 ? all.length : at
  return [...all.slice(0, put), { ...section, module }, ...all.slice(put)]
}, core))

export default function SettingsPage() {
  const can = useCan()
  const on = useFeatureCheck()
  const { isPending } = useFeatures()
  const installed = useModuleCheck()
  const { section } = useParams()
  const sections = allSections()
  if (!section) return <Navigate to="/settings/profile" replace />
  const chosen = sections.find((s) => s.id === section)
  return (
    <>
      <PageHeader title={tr('Account settings')} />
      <SettingsLayout sections={sections.filter((s) => can(s.permission) && on(s.feature) && installed.has(s.module))} current={section} to={(id) => `/settings/${id}`}>
        {!chosen ? (
          <p>{tr('There is no such section.')}</p>
        ) : !can(chosen.permission) ? (
          <Forbidden />
        ) : (chosen.feature && isPending) || (chosen.module && installed.isPending) ? (
          <Loading />
        ) : !on(chosen.feature) || !installed.has(chosen.module) ? (
          <SwitchedOff />
        ) : (
          <div key={chosen.id}>{chosen.screen()}</div>
        )}
      </SettingsLayout>
    </>
  )
}
