// The shapes of what is sent and received about a team's API keys and webhooks.
import { moment } from '@/api/schema'
import { z } from '@/lib/zod'

export const keyStatus = z.enum(['active', 'revoked', 'expired', 'stopped'])

export const apiKey = z.object({
  id: z.string(),
  name: z.string(),
  /** How the key begins, to tell keys apart. The key itself is shown once, when it is made. */
  prefix: z.string(),
  permissions: z.array(z.string()),
  ratePerMinute: z.number(),
  /** Stopped: whoever made it can no longer do anything it allows. */
  status: keyStatus,
  createdBy: z.string(),
  createdAt: moment,
  expiresAt: moment,
  lastUsedAt: moment.nullable(),
  revokedAt: moment.nullable(),
})

export const apiKeys = z.object({
  items: z.array(apiKey),
  /** All that a key may be given; `grantable` is what the one asking could give. */
  permissions: z.array(z.object({ permission: z.string(), label: z.string(), grantable: z.boolean() })),
})

export const newSecret = z.object({ secret: z.string() })

export const webhook = z.object({
  id: z.string(),
  /** Cut after the host for those who may not set webhooks up. */
  url: z.string(),
  description: z.string(),
  events: z.array(z.string()),
  enabled: z.boolean(),
  /** Whoever last set it up no longer could: saving it again puts that right. */
  stopped: z.boolean(),
  keptBy: z.string(),
  createdAt: moment,
  updatedAt: moment,
})

export const webhooks = z.object({
  items: z.array(webhook),
  /** The events the one asking could choose. */
  events: z.array(z.string()),
})

export const webhookDelivery = z.object({
  id: z.string(),
  event: z.string(),
  status: z.enum(['pending', 'sending', 'sent', 'failed', 'skipped']),
  attempts: z.number(),
  responseStatus: z.number().nullable(),
  lastError: z.string(),
  /** Null for a reader who may not see what it is about. */
  payload: z.record(z.string(), z.unknown()).nullable(),
  createdAt: moment,
  sentAt: moment.nullable(),
  nextAttemptAt: moment.nullable(),
})

export type ApiKey = z.infer<typeof apiKey>
export type ApiKeys = z.infer<typeof apiKeys>
export type Webhook = z.infer<typeof webhook>
export type Webhooks = z.infer<typeof webhooks>
export type WebhookDelivery = z.infer<typeof webhookDelivery>
