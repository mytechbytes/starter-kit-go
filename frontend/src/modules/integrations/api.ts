// The requests about a team's API keys and webhooks.
import { type Proof } from '@/api'
import { request } from '@/api/client'
import { at, id, listQuery } from '@/api/query'
import { listOf } from '@/api/schema'
import type { ListParams } from '@/data/source'

import * as s from './schema'

export * from './schema'

export interface NewKey extends Proof {
  name: string
  permissions: string[]
  expiresInDays: number
  ratePerMinute: number
}

export const keysApi = {
  list: (teamId: string) => request('GET', at(teamId, '/api-keys'), s.apiKeys),
  /** The answer holds the key, which is not shown again. */
  create: (teamId: string, body: NewKey) => request('POST', at(teamId, '/api-keys'), s.newSecret, { body }),
  revoke: (teamId: string, keyId: string) => request('DELETE', at(teamId, `/api-keys/${id(keyId)}`), null),
}

export interface WebhookInput {
  url?: string
  description?: string
  events?: string[]
  enabled?: boolean
  /** Asked for when where or what is sent changes. */
  currentPassword?: string
}

const hook = (teamId: string, webhookId: string, rest = '') => at(teamId, `/webhooks/${id(webhookId)}${rest}`)

export const webhooksApi = {
  list: (teamId: string) => request('GET', at(teamId, '/webhooks'), s.webhooks),
  /** The answer holds the signing secret, which is not shown again. */
  create: (teamId: string, body: WebhookInput) => request('POST', at(teamId, '/webhooks'), s.newSecret, { body }),
  save: (teamId: string, webhookId: string, body: WebhookInput) => request('PATCH', hook(teamId, webhookId), null, { body }),
  remove: (teamId: string, webhookId: string) => request('DELETE', hook(teamId, webhookId), null),
  newSecret: (teamId: string, webhookId: string, body: Proof) => request('POST', hook(teamId, webhookId, '/secret'), s.newSecret, { body }),
  test: (teamId: string, webhookId: string) => request('POST', hook(teamId, webhookId, '/test'), null),
  deliveries: (teamId: string, webhookId: string, params: ListParams) =>
    request('GET', hook(teamId, webhookId, '/deliveries'), listOf(s.webhookDelivery), { query: listQuery(params) }),
  again: (teamId: string, webhookId: string, deliveryId: string) =>
    request('POST', hook(teamId, webhookId, `/deliveries/${id(deliveryId)}/redeliver`), null),
}
