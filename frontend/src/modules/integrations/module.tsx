// API keys and webhooks: what programs call the API with for a team, and what tells other systems what happens in it.
import { lazy } from 'react'

import { defineModule } from '@/core/module'
import { msg } from '@/lib/i18n'

import { integrationsFlag as flag, integrationsMay as may } from './permissions'

const ApiKeysPage = lazy(() => import('./keys-page'))
const WebhooksPage = lazy(() => import('./webhooks-page'))
const WebhookPage = lazy(() => import('./webhook-page'))

export default defineModule({
  name: 'integrations',
  screens: [
    { path: '/teams/:teamId/api-keys', element: <ApiKeysPage />, feature: flag },
    { path: '/teams/:teamId/webhooks', element: <WebhooksPage />, feature: flag },
    { path: '/teams/:teamId/webhooks/:webhookId', element: <WebhookPage />, feature: flag },
  ],
  teamTabs: [
    { id: 'api-keys', label: msg('API keys'), feature: flag, shown: (held) => held(may.viewKeys) },
    { id: 'webhooks', label: msg('Webhooks'), feature: flag, shown: (held) => held(may.viewWebhooks) },
  ],
})
