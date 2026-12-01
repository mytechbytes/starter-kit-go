// The permissions the screens ask about, as the server writes them: "scope:module.resource.action". The server owns
// the list and decides; these only choose what to show.
export const may = {
  viewDashboard: 'platform:dashboard.dashboard.read',
  viewUsers: 'platform:users.user.read',
  createUsers: 'platform:users.user.create',
  updateUsers: 'platform:users.user.update',
  deleteUsers: 'platform:users.user.delete',
  recoverUsers: 'platform:users.user.recover',
  viewRoles: 'platform:authorization.role.read',
  createRoles: 'platform:authorization.role.create',
  updateRoles: 'platform:authorization.role.update',
  deleteRoles: 'platform:authorization.role.delete',
  viewPermissions: 'platform:authorization.permission.read',
  viewAllTeams: 'platform:teams.team.read',
  updateAllTeams: 'platform:teams.team.update',
  deleteAllTeams: 'platform:teams.team.delete',
  restoreTeams: 'platform:teams.team.restore',
  impersonate: 'platform:users.user.impersonate',
  viewAudit: 'platform:audit.log.read',
  viewDeliveries: 'platform:notifications.delivery.read',
  viewFeatures: 'platform:features.flag.read',
  updateFeatures: 'platform:features.flag.update',
  viewSettings: 'platform:settings.settings.read',
  updateSettings: 'platform:settings.settings.update',
  createTeams: 'own:teams.team.create',
  viewTemplates: 'platform:notifications.template.read',
  updateTemplates: 'platform:notifications.template.update',
  viewTranslations: 'platform:translations.translation.read',
  updateTranslations: 'platform:translations.translation.update',
} as const

/** What a person may do within one team. A team's screens ask these of that team's own list. */
export const teamMay = {
  update: 'team:teams.team.update',
  remove: 'team:teams.team.delete',
  transfer: 'team:teams.ownership.update',
  viewMembers: 'team:members.member.read',
  addMembers: 'team:members.member.create',
  invite: 'team:members.member.invite',
  updateMembers: 'team:members.member.update',
  removeMembers: 'team:members.member.remove',
  createRoles: 'team:authorization.role.create',
  viewRoles: 'team:authorization.role.read',
  updateRoles: 'team:authorization.role.update',
  deleteRoles: 'team:authorization.role.delete',
  /** Who the team is billed as, and whether its card is charged. */
} as const

/** The four parts of a permission. */
export function partsOf(permission: string) {
  const [scope, rest = ''] = permission.split(':')
  const [module = '', resource = '', action = ''] = rest.split('.')
  return { scope, module, resource, action }
}
