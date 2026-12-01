// Which screen each address shows, and the permission it needs. Add a page here and in app.config.ts.
import { type ReactNode, lazy } from 'react'
import { Navigate } from 'react-router-dom'

import { may } from '@/auth/permissions'
import { useCan } from '@/auth/session'
import { added } from '@/core/modules'

// Each screen's code is loaded when it is first opened.
const SignInPage = lazy(() => import('@/features/auth/sign-in-page'))
const RegisterPage = lazy(() => import('@/features/auth/register-page'))
const ForgotPasswordPage = lazy(() => import('@/features/auth/forgot-password-page'))
const ResetPasswordPage = lazy(() => import('@/features/auth/reset-password-page'))
const AcceptInvitationPage = lazy(() => import('@/features/auth/accept-invitation-page'))
const VerifyEmailPage = lazy(() => import('@/features/auth/verify-email-page'))
const CompleteProfilePage = lazy(() => import('@/features/auth/complete-profile-page'))
const LinkAccountPage = lazy(() => import('@/features/auth/link-account-page'))
const CallbackPage = lazy(() => import('@/features/auth/callback-page'))
const TwoFactorPage = lazy(() => import('@/features/auth/two-factor-page'))
const LoginHistoryPage = lazy(() => import('@/features/security/history-pages').then((m) => ({ default: m.LoginHistoryPage })))
const SecurityActivityPage = lazy(() => import('@/features/security/history-pages').then((m) => ({ default: m.SecurityActivityPage })))
const TermsPage = lazy(() => import('@/features/auth/legal-pages').then((m) => ({ default: m.TermsPage })))
const PrivacyPage = lazy(() => import('@/features/auth/legal-pages').then((m) => ({ default: m.PrivacyPage })))
const DashboardPage = lazy(() => import('@/features/dashboard/dashboard-page'))
const UsersPage = lazy(() => import('@/features/users/users-page'))
const NewUserPage = lazy(() => import('@/features/users/new-user-page'))
const UserPage = lazy(() => import('@/features/users/user-page'))
const RolesPage = lazy(() => import('@/features/roles/roles-page'))
const NewRolePage = lazy(() => import('@/features/roles/new-role-page'))
const RolePage = lazy(() => import('@/features/roles/role-page'))
const PermissionsPage = lazy(() => import('@/features/roles/permissions-page'))
const ProfilePage = lazy(() => import('@/features/account/profile-page'))
const SettingsPage = lazy(() => import('@/features/settings/settings-page'))
const ThemePage = lazy(() => import('@/features/theme/theme-page'))
const NotificationsPage = lazy(() => import('@/features/notifications/notifications-page'))
const AdminTeamsPage = lazy(() => import('@/features/admin/teams-page'))
const DeletedTeamsPage = lazy(() => import('@/features/admin/deleted-teams-page'))
const AdminTeamPage = lazy(() => import('@/features/admin/team-page'))
const AuditPage = lazy(() => import('@/features/admin/audit-page'))
const MessagesPage = lazy(() => import('@/features/admin/messages-page'))
const FeaturesPage = lazy(() => import('@/features/flags/features-page'))
const DeletedUsersPage = lazy(() => import('@/features/users/deleted-page'))
const TemplatesPage = lazy(() => import('@/features/notifications/templates-page'))
const TemplatePage = lazy(() => import('@/features/notifications/template-page'))
const TranslationsPage = lazy(() => import('@/features/translations/translations-page'))
const TeamPage = lazy(() => import('@/features/teams/team-page'))
const MembersPage = lazy(() => import('@/features/teams/members-page'))
const MemberPage = lazy(() => import('@/features/teams/member-page'))
const InvitationsPage = lazy(() => import('@/features/teams/invitations-page'))
const TeamRolesPage = lazy(() => import('@/features/teams/roles-page'))
const TeamInvitationPage = lazy(() => import('@/features/teams/invitation-page'))

/** The platform's figures for those who may see them; everyone else starts on their own page. */
function Home() {
  return useCan()(may.viewDashboard) ? <DashboardPage /> : <Navigate to="/profile" replace />
}

export interface Screen {
  path: string
  element: ReactNode
  /** Without one, anyone signed in may open it. */
  permission?: string
  /** The feature that must be switched on. */
  feature?: string
  /** The module it is part of, which the server must have too. */
  module?: string
}

/** Open without signing in. Someone signed in is sent on, unless `always`: a link from an email must open for anyone. */
export const publicScreens: (Screen & { always?: boolean })[] = [
  { path: '/sign-in', element: <SignInPage /> },
  { path: '/register', element: <RegisterPage /> },
  { path: '/forgot-password', element: <ForgotPasswordPage /> },
  { path: '/reset-password', element: <ResetPasswordPage />, always: true },
  { path: '/accept-invitation', element: <AcceptInvitationPage />, always: true },
  { path: '/team-invitation', element: <TeamInvitationPage />, always: true },
  { path: '/verify-email', element: <VerifyEmailPage />, always: true },
  // Signing in on these two moves on to the address asked for.
  { path: '/complete-profile', element: <CompleteProfilePage /> },
  { path: '/link-account', element: <LinkAccountPage /> },
  { path: '/two-factor', element: <TwoFactorPage /> },
  { path: '/auth/callback', element: <CallbackPage />, always: true },
  { path: '/terms', element: <TermsPage />, always: true },
  { path: '/privacy', element: <PrivacyPage />, always: true },
]

const core: Screen[] = [
  { path: '/', element: <Home /> },
  { path: '/users', element: <UsersPage />, permission: may.viewUsers },
  { path: '/users/new', element: <NewUserPage />, permission: may.createUsers },
  { path: '/users/:id', element: <UserPage />, permission: may.viewUsers },
  { path: '/roles', element: <RolesPage />, permission: may.viewRoles },
  { path: '/roles/new', element: <NewRolePage />, permission: may.createRoles },
  { path: '/roles/permissions', element: <PermissionsPage />, permission: may.viewPermissions },
  { path: '/roles/:id', element: <RolePage />, permission: may.viewRoles },
  // What a person may do in a team is asked of that team, by the page.
  { path: '/teams/:teamId', element: <TeamPage /> },
  { path: '/teams/:teamId/members', element: <MembersPage /> },
  { path: '/teams/:teamId/members/:memberId', element: <MemberPage /> },
  { path: '/teams/:teamId/invitations', element: <InvitationsPage /> },
  { path: '/teams/:teamId/roles', element: <TeamRolesPage /> },
  { path: '/admin/teams', element: <AdminTeamsPage />, permission: may.viewAllTeams },
  { path: '/admin/teams/deleted', element: <DeletedTeamsPage />, permission: may.restoreTeams },
  { path: '/admin/teams/:teamId', element: <AdminTeamPage />, permission: may.viewAllTeams },
  { path: '/admin/audit', element: <AuditPage />, permission: may.viewAudit },
  { path: '/admin/messages', element: <MessagesPage />, permission: may.viewDeliveries },
  { path: '/admin/features', element: <FeaturesPage />, permission: may.viewFeatures },
  { path: '/users/deleted', element: <DeletedUsersPage />, permission: may.deleteUsers },
  { path: '/notifications', element: <NotificationsPage /> },
  { path: '/admin/templates', element: <TemplatesPage />, permission: may.viewTemplates },
  { path: '/admin/templates/:event/:channel', element: <TemplatePage />, permission: may.viewTemplates },
  { path: '/admin/translations', element: <TranslationsPage />, permission: may.viewTranslations },
  { path: '/profile', element: <ProfilePage /> },
  { path: '/settings', element: <SettingsPage /> },
  { path: '/settings/security/history', element: <LoginHistoryPage /> },
  { path: '/settings/security/activity', element: <SecurityActivityPage /> },
  { path: '/settings/:section', element: <SettingsPage /> },
  { path: '/theme', element: <ThemePage /> },
]

/** The core's screens and each module's. */
export const screens: Screen[] = [...core, ...added('screens')]
