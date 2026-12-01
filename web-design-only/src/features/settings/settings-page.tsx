import { Navigate, useParams } from 'react-router-dom'

import { PageHeader } from '@/components/app/page'
import { SettingsLayout, type SettingsSection } from '@/components/app/settings-layout'
import { Forbidden } from '@/auth/guards'
import { useCan } from '@/auth/session'
import { ExportSection, NotificationsSection, WorkspaceSection } from '@/features/settings/other-sections'
import { BillingSection, TeamMembersSection, TeamsSection } from '@/features/settings/preview-sections'
import { ProfileSection } from '@/features/settings/profile-section'
import { DeleteSection, SecuritySection } from '@/features/settings/security-section'

// A new section is a line here: its address, name, screen and, if not for everyone, a permission.
const sections: (SettingsSection & { screen: () => React.ReactNode; permission?: string })[] = [
  { id: 'profile', label: 'My profile', screen: () => <ProfileSection /> },
  { id: 'security', label: 'Security', screen: () => <SecuritySection /> },
  { id: 'teams', label: 'Teams', screen: () => <TeamsSection /> }, // design only
  { id: 'members', label: 'Team members', screen: () => <TeamMembersSection /> }, // design only
  { id: 'notifications', label: 'Notifications', screen: () => <NotificationsSection /> },
  { id: 'billing', label: 'Billing', screen: () => <BillingSection /> }, // design only
  { id: 'workspace', label: 'Workspace', screen: () => <WorkspaceSection />, permission: 'settings.view' },
  { id: 'export', label: 'Data export', screen: () => <ExportSection /> },
  { id: 'delete', label: 'Delete account', screen: () => <DeleteSection />, danger: true },
]

export default function SettingsPage() {
  const can = useCan()
  const { section } = useParams()
  if (!section) return <Navigate to="/settings/profile" replace />
  const chosen = sections.find((s) => s.id === section)
  return (
    <>
      <PageHeader title="Account settings" />
      <SettingsLayout sections={sections.filter((s) => can(s.permission))} current={section} to={(id) => `/settings/${id}`}>
        {!chosen ? <p>There is no such section.</p> : can(chosen.permission) ? <div key={chosen.id}>{chosen.screen()}</div> : <Forbidden />}
      </SettingsLayout>
    </>
  )
}
