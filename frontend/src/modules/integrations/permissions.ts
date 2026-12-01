// What a team's API keys and webhooks ask permission for, in that team.
export const integrationsMay = {
  viewKeys: 'team:integrations.key.read',
  updateKeys: 'team:integrations.key.update',
  viewWebhooks: 'team:integrations.webhook.read',
  updateWebhooks: 'team:integrations.webhook.update',
} as const

/** The flag that switches both on and off. */
export const integrationsFlag = 'integrations'
