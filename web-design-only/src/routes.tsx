// Which screen each address shows, and the permission it needs. Add a page here and in app.config.ts.
import { type ReactNode, lazy } from 'react'

// Each screen's code is loaded when it is first opened.
const SignInPage = lazy(() => import('@/features/auth/sign-in-page'))
const RegisterPage = lazy(() => import('@/features/auth/register-page'))
const ForgotPasswordPage = lazy(() => import('@/features/auth/forgot-password-page'))
const ResetPasswordPage = lazy(() => import('@/features/auth/reset-password-page'))
const AcceptInvitationPage = lazy(() => import('@/features/auth/accept-invitation-page'))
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

export interface Screen {
  path: string
  element: ReactNode
  /** Without one, anyone signed in may open it. */
  permission?: string
}

/** Open without signing in. Someone signed in is sent on, unless `always`: a link from an email must open for anyone. */
export const publicScreens: (Screen & { always?: boolean })[] = [
  { path: '/sign-in', element: <SignInPage /> },
  { path: '/register', element: <RegisterPage /> },
  { path: '/forgot-password', element: <ForgotPasswordPage /> },
  { path: '/reset-password', element: <ResetPasswordPage />, always: true },
  { path: '/accept-invitation', element: <AcceptInvitationPage />, always: true },
]

export const screens: Screen[] = [
  { path: '/', element: <DashboardPage />, permission: 'dashboard.view' },
  { path: '/users', element: <UsersPage />, permission: 'users.view' },
  { path: '/users/new', element: <NewUserPage />, permission: 'users.create' },
  { path: '/users/:id', element: <UserPage />, permission: 'users.view' },
  { path: '/roles', element: <RolesPage />, permission: 'roles.view' },
  { path: '/roles/new', element: <NewRolePage />, permission: 'roles.create' },
  { path: '/roles/permissions', element: <PermissionsPage />, permission: 'roles.view' },
  { path: '/roles/:id', element: <RolePage />, permission: 'roles.view' },
  { path: '/profile', element: <ProfilePage /> },
  { path: '/settings', element: <SettingsPage /> },
  { path: '/settings/:section', element: <SettingsPage /> },
  { path: '/theme', element: <ThemePage /> },
]
