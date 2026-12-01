// Feature flags as the server keeps them.
import type { FeatureFlag } from '@/api/schema'

import { type Context, invalid, now, ok, refuse, word, planning } from './kit'

type Route = [Context['request']['method'], string, (context: Context) => ReturnType<typeof ok>]

const everyone = () => ({ targeted: false, planIds: [] as string[], teamIds: [] as string[], percent: 0 })

const builtIn = (): FeatureFlag[] =>
  [
    ['billing', 'Billing', 'Plans, invoices and payments, for teams and administrators. While off, nothing new is billed.'],
    ['team_creation', 'Creating teams', 'People making teams of their own. Teams that exist, and personal teams, stay as they are.'],
    ['social_sign_in', 'Sign-in with Google, Microsoft and Apple', 'Anyone who signs in no other way cannot sign in while it is off.'],
    ['mobile_sign_in', 'Sign-in with a mobile number', 'Anyone who signs in no other way cannot sign in while it is off.'],
    ['passkey_sign_in', 'Sign-in with passkeys', 'Anyone who signs in no other way cannot sign in while it is off.'],
    ['integrations', 'API keys and webhooks', "Programs calling the API with a team's key, and messages to other systems. While off, keys are refused and nothing is sent."],
  ].map(([key, name, description]) => ({ key, name, description, enabled: true, builtIn: true, updatedAt: null, updatedBy: '', ...everyone() }))

/** What a test may look at or change. */
export const switches = { flags: builtIn() }
export function resetFeatures() {
  switches.flags = builtIn()
}
export const featureOn = (key: string) => switches.flags.find((f) => f.key === key)?.enabled === true

const list = () => ok({ items: switches.flags })
const found = (key: string) => switches.flags.find((f) => f.key === key) ?? refuse(404, 'There is nothing at this address.')

export const featureRoutes: Route[] = [
  ['GET', '/teams/:id/features', ({ me, params }) => {
    me()
    return ok({ features: Object.fromEntries(switches.flags.map((f) => [f.key, f.enabled && (!f.targeted || f.teamIds.includes(params[0]))])) })
  }],
  ['GET', '/admin/feature-targets', ({ db, me, request }) => {
    me('platform:features.flag.read')
    const q = String(request.query?.q ?? '').toLowerCase()
    return ok({
      plans: planning.offered(db),
      teams: db.teams.filter((t) => !t.isPersonal && t.name.toLowerCase().includes(q)).map(({ id, name }) => ({ id, name })),
    })
  }],
  ['GET', '/features', () => ok({ features: Object.fromEntries(switches.flags.map((f) => [f.key, f.enabled])) })],
  ['GET', '/admin/features', ({ me }) => {
    me('platform:features.flag.read')
    return list()
  }],
  ['POST', '/admin/features', ({ body, me }) => {
    const self = me('platform:features.flag.update')
    const key = String(body.key)
    if (switches.flags.some((f) => f.key === key)) invalid('key', 'There is a feature of this key already.')
    switches.flags.push({ key, name: word(body.name, 'name', 'a name'), description: String(body.description ?? ''), enabled: false, builtIn: false, updatedAt: now(), updatedBy: self.name, ...everyone() })
    return ok({ items: switches.flags }, 201)
  }],
  ['PATCH', '/admin/features/:key', ({ body, params, me }) => {
    const self = me('platform:features.flag.update')
    const { audience, ...changes } = body as Record<string, unknown> & { audience?: Partial<FeatureFlag> }
    Object.assign(found(params[0]), changes, audience, { updatedAt: now(), updatedBy: self.name })
    return list()
  }],
  ['DELETE', '/admin/features/:key', ({ params, me }) => {
    me('platform:features.flag.update')
    if (found(params[0]).builtIn) refuse(409, 'A built-in feature cannot be removed. Switch it off instead.')
    switches.flags = switches.flags.filter((f) => f.key !== params[0])
    return list()
  }],
]
