// API keys and webhooks, as the stand-in server keeps them: what a screen can run into. The rules themselves are tested
// with the server.
import { featureOn } from '@/test/fake-api/features'
import { type Context, type Route, counts, done, invalid, newId, now, ok, refuse, word } from '@/test/fake-api/kit'
import { queryList } from '@/test/fake-api/query'
import { inTeam, teamPermissions } from '@/test/fake-api/teams'

import type { ApiKey, Webhook, WebhookDelivery } from '../schema'

const grantable = [
  'teams.team.read', 'teams.team.update', 'members.member.read', 'members.member.create', 'members.member.invite',
  'members.member.update', 'members.member.remove', 'authorization.role.read', 'billing.subscription.read',
  'billing.invoice.read', 'billing.payment.read',
].map((p) => `team:${p}`)

const events = ['team.updated', 'team.member_invited', 'team.member_removed', 'billing.invoice_issued']

const DAY = 86_400_000
const from = (days: number) => new Date(Date.now() + days * DAY).toISOString()

interface Kept {
  keys: Record<string, ApiKey[]>
  hooks: Record<string, Webhook[]>
  deliveries: Record<string, WebhookDelivery[]>
}

const seeded = (): Kept => {
  const key = { permissions: ['team:teams.team.read', 'team:members.member.read'], ratePerMinute: 120, createdBy: 'Sam Taylor', createdAt: from(-20), expiresAt: from(70) }
  const delivery = { attempts: 1, lastError: '', createdAt: from(-1), sentAt: null, nextAttemptAt: null, payload: { type: 'team.updated' } }
  return {
    keys: {
      t1: [
        { ...key, id: 'key-1', name: 'Nightly sync', prefix: 'sk_Ab12Cd', status: 'active', lastUsedAt: from(-1), revokedAt: null },
        { ...key, id: 'key-2', name: 'Old script', prefix: 'sk_Zz98Yx', status: 'revoked', lastUsedAt: null, revokedAt: from(-5) },
      ],
    },
    hooks: {
      t1: [
        {
          id: 'hook-1', url: 'https://hooks.example.com/in', description: 'Our system', events: ['team.updated', 'team.member_invited'],
          enabled: true, stopped: false, keptBy: 'Sam Taylor', createdAt: from(-10), updatedAt: from(-2),
        },
      ],
    },
    deliveries: {
      'hook-1': [
        { ...delivery, id: 'del-1', event: 'team.updated', status: 'sent', responseStatus: 200, sentAt: from(-1) },
        { ...delivery, id: 'del-2', event: 'team.member_invited', status: 'failed', attempts: 6, responseStatus: null, lastError: 'could not connect', createdAt: from(-2) },
      ],
    },
  }
}

/** What a test may look at or change. */
export const integrations = seeded()
export function reset() {
  Object.assign(integrations, seeded())
}
counts.apiKeys = (teamId) => (integrations.keys[teamId] ?? []).filter((k) => k.status === 'active').length
counts.webhooks = (teamId) => (integrations.hooks[teamId] ?? []).length

/** An address of one team's integrations, closed while they are switched off. */
const on = (needs: string, handle: Parameters<typeof inTeam>[1]) => {
  const admitted = inTeam(`integrations.${needs}`, handle)
  return (context: Context) => {
    if (!featureOn('integrations')) refuse(403, 'This feature is switched off.', undefined, 'feature_disabled')
    return admitted(context)
  }
}

const secretOf = (prefix: string) => ({ secret: `${prefix}${newId('x').slice(2)}0123456789abcdefghij` })

function made(proven: (context: Context) => void): Route[] {
  const hookOf = ({ params }: Context) =>
    integrations.hooks[params[0]]?.find((h) => h.id === params[1]) ?? refuse(404, 'There is nothing at this address.')

  const draft = (context: Context) => {
    const { body } = context
    if (body.url !== undefined && !/^https:\/\/\S+$/.test(String(body.url))) invalid('url', 'Enter an https address on the public internet.')
    if (Array.isArray(body.events) && body.events.length === 0) invalid('events', 'Choose at least one event.')
    return Object.fromEntries(['url', 'description', 'events', 'enabled'].filter((k) => body[k] !== undefined).map((k) => [k, body[k]]))
  }

  return [
    ['GET', '/teams/:id/api-keys', on('key.read', ({ team, can }) =>
      ok({
        items: integrations.keys[team.id] ?? [],
        permissions: teamPermissions
          .filter((p) => grantable.includes(p.permission))
          .map((p) => ({ permission: p.permission, label: p.label, grantable: can.has('team:integrations.key.update') && can.has(p.permission) })),
      }))],
    ['POST', '/teams/:id/api-keys', on('key.update', (context) => {
      proven(context)
      const name = word(context.body.name, 'name', 'a name')
      const made = secretOf('sk_')
      ;(integrations.keys[context.team.id] ??= []).unshift({
        id: newId('key'), name, prefix: made.secret.slice(0, 9), permissions: context.body.permissions as string[],
        ratePerMinute: Number(context.body.ratePerMinute), status: 'active', createdBy: context.self.name, createdAt: now(),
        expiresAt: from(Number(context.body.expiresInDays)), lastUsedAt: null, revokedAt: null,
      })
      return ok(made, 201)
    })],
    ['DELETE', '/teams/:id/api-keys/:key', on('key.update', ({ team, params }) => {
      const key = integrations.keys[team.id]?.find((k) => k.id === params[1]) ?? refuse(404, 'There is nothing at this address.')
      Object.assign(key, { status: 'revoked', revokedAt: now() })
      return done
    })],

    ['GET', '/teams/:id/webhooks', on('webhook.read', ({ team, can }) => {
      const mayUpdate = can.has('team:integrations.webhook.update')
      const items = integrations.hooks[team.id] ?? []
      return ok({
        items: mayUpdate ? items : items.map((h) => ({ ...h, url: `${new URL(h.url).origin}/…` })),
        events: mayUpdate ? events : [],
      })
    })],
    ['POST', '/teams/:id/webhooks', on('webhook.update', (context) => {
      proven(context)
      ;(integrations.hooks[context.team.id] ??= []).push({
        id: newId('hook'), url: '', description: '', events: [], enabled: true, stopped: false, keptBy: context.self.name,
        createdAt: now(), updatedAt: now(), ...draft(context),
      })
      return ok(secretOf('whsec_'), 201)
    })],
    ['PATCH', '/teams/:id/webhooks/:hook', on('webhook.update', (context) => {
      const hook = hookOf(context)
      if (context.body.url !== undefined || context.body.events !== undefined) proven(context)
      Object.assign(hook, draft(context), { keptBy: context.self.name, stopped: false, updatedAt: now() })
      return done
    })],
    ['DELETE', '/teams/:id/webhooks/:hook', on('webhook.update', (context) => {
      const { id } = hookOf(context)
      integrations.hooks[context.team.id] = integrations.hooks[context.team.id].filter((h) => h.id !== id)
      return done
    })],
    ['POST', '/teams/:id/webhooks/:hook/secret', on('webhook.update', (context) => {
      hookOf(context)
      proven(context)
      return ok(secretOf('whsec_'))
    })],
    ['POST', '/teams/:id/webhooks/:hook/test', on('webhook.update', (context) => {
      const hook = hookOf(context)
      ;(integrations.deliveries[hook.id] ??= []).unshift({
        id: newId('del'), event: 'webhook.ping', status: 'pending', attempts: 0, responseStatus: null, lastError: '',
        payload: { type: 'webhook.ping' }, createdAt: now(), sentAt: null, nextAttemptAt: now(),
      })
      return { status: 202, body: undefined }
    })],
    ['GET', '/teams/:id/webhooks/:hook/deliveries', on('webhook.read', (context) =>
      ok(queryList(integrations.deliveries[hookOf(context).id] ?? [], context.request.query ?? {}, { text: () => '', sorts: { createdAt: (d) => d.createdAt } })))],
    ['POST', '/teams/:id/webhooks/:hook/deliveries/:delivery/redeliver', on('webhook.update', (context) => {
      const hook = hookOf(context)
      const list = integrations.deliveries[hook.id]
      const old = list.find((d) => d.id === context.params[2]) ?? refuse(404, 'There is nothing at this address.')
      list.unshift({ ...old, id: newId('del'), status: 'pending', attempts: 0, responseStatus: null, lastError: '', createdAt: now(), sentAt: null, nextAttemptAt: now() })
      return { status: 202, body: undefined }
    })],
  ]
}

export const routes = made((context) => context.proven())
