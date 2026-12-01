// Billing, as the stand-in server keeps it: the rules a screen can run into. The server's own tests are in the server's folder.

import { raw } from '@/test/fake-api/data'
import { z } from '@/lib/zod'
import { featureOn } from '@/test/fake-api/features'
import { type Context, type Database, type Route, counts, done, finders, invalid, newId, now, ok, planning, refuse, word } from '@/test/fake-api/kit'
import { queryList } from '@/test/fake-api/query'
import { held, inTeam, rolesOf } from '@/test/fake-api/teams'

import * as s from '../schema'

const moment = z.string()
import type { Autopay, BillingDetails, CheckoutStatus, Coupon, Invoice, InvoiceDetail, Payment, Subscription, UnappliedMoney } from '../schema'

/** The payment provider, as far as a screen meets it. What a test may look at or change. */
const quiet = () => ({
  coupons: [] as Coupon[],
  details: {} as Record<string, BillingDetails>,
  /** What a test adds to an invoice as it is shown: credit notes, credit used, tax in parts. */
  onInvoice: {} as Record<string, Partial<InvoiceDetail>>,
  credit: [] as { currency: string; amountMinor: number }[],
  autopay: { available: true, active: null, waiting: null } as Autopay,
  /** What was asked when a card was set up. */
  mandate: null as Record<string, unknown> | null,
  provider: 'razorpay',
  /** What asking about any checkout answers. */
  status: 'open' as CheckoutStatus,
  asked: 0,
  refundsAre: 'paid' as Payment['status'],
  unapplied: [] as UnappliedMoney[],
  /** Recorded payments to be treated as made through the provider. */
  paidOnline: [] as string[],
})
export const online = quiet()
export function reset() {
  Object.assign(online, quiet())
}

function usage(db: Database, team: Database['teams'][number]) {
  const running = db.billing.subscriptions.find((s) => s.teamId === team.id && s.status === 'active')
  const limits: Record<string, number> = (running ? db.billing.plans.find((p) => p.id === running.planId)?.limits : db.billing.settings.freeLimits) ?? {}
  const used: Record<string, number> = {
    members: team.members.filter((m) => m.status !== 'removed').length + team.invitations.filter((i) => i.status === 'pending').length,
    apiKeys: counts.apiKeys?.(team.id) ?? 0,
    webhooks: counts.webhooks?.(team.id) ?? 0,
    roles: rolesOf(team).filter((r) => !r.shared).length,
    storageMb: team.logoUrl ? 1 : 0,
    apiRequests: 0,
  }
  return Object.entries(used).map(([what, n]) => ({ what, used: n, limit: limits[what] ?? null }))
}

type Stored = Database['billing']['invoices'][number]
type Money = Database['billing']['payments'][number]

const currencies = [
  { code: 'EUR', name: 'Euro', digits: 2 },
  { code: 'JPY', name: 'Japanese yen', digits: 0 },
  { code: 'USD', name: 'US dollar', digits: 2 },
]

const today = () => new Date().toISOString().slice(0, 10)
const teamName = (db: Database, id: string) => db.teams.find((t) => t.id === id)?.name ?? ''
const userName = (db: Database, id: string) => db.users.find((u) => u.id === id)?.name ?? ''
const missing = () => refuse(404, 'There is nothing at this address.', undefined, 'not_found')

const pendingOn = (db: Database, invoiceId: string) =>
  db.billing.payments.filter((p) => p.invoiceId === invoiceId && p.status === 'pending').reduce((sum, p) => sum + p.amountMinor, 0)

export function invoiceView(db: Database, i: Stored): Invoice {
  const subtotal = i.items.reduce((sum, item) => sum + item.quantity * item.unitAmountMinor, 0)
  const tax = Math.floor((subtotal * i.taxRateBps + 5000) / 10_000)
  const owing = i.status === 'pending' || i.status === 'partially_paid'
  return {
    id: i.id, number: i.number, teamId: i.teamId, teamName: teamName(db, i.teamId), status: i.status,
    overdue: owing && i.dueOn !== null && i.dueOn < today(), currency: i.currency, subtotalMinor: subtotal, taxLabel: i.taxLabel,
    discountMinor: 0, discountLabel: '', creditedMinor: 0, taxRateBps: i.taxRateBps, taxMinor: tax, totalMinor: subtotal + tax, paidMinor: i.paidMinor, refundedMinor: i.refundedMinor,
    pendingMinor: pendingOn(db, i.id), outstandingMinor: owing ? subtotal + tax - i.paidMinor : 0, issuedAt: i.issuedAt, dueOn: i.dueOn,
    periodStart: i.periodStart, periodEnd: i.periodEnd, createdAt: i.createdAt,
  }
}

const providerOf = (p: Money) => (online.paidOnline.includes(p.id) ? 'razorpay' : p.provider)

const refundedOf = (db: Database, paymentId: string) =>
  db.billing.payments.filter((p) => p.refundsPaymentId === paymentId && p.status === 'paid').reduce((sum, p) => sum + p.amountMinor, 0)

function paymentView(db: Database, p: Money, administrator: boolean): Payment {
  return {
    ...p,
    provider: providerOf(p),
    invoiceNumber: db.billing.invoices.find((i) => i.id === p.invoiceId)?.number ?? '',
    teamName: teamName(db, p.teamId),
    refundedMinor: refundedOf(db, p.id),
    notes: administrator ? p.notes : '',
    cancelReason: administrator ? p.cancelReason : '',
    recordedBy: administrator ? userName(db, p.recordedBy) : '',
  }
}

function detail(db: Database, i: Stored, payments: boolean, administrator: boolean): InvoiceDetail {
  return {
    ...invoiceView(db, i), notes: i.notes, billedTo: i.billedTo, billedFrom: i.billedFrom,
    items: i.items.map((item) => ({ ...item, amountMinor: item.quantity * item.unitAmountMinor })),
    payments: payments ? db.billing.payments.filter((p) => p.invoiceId === i.id).map((p) => paymentView(db, p, administrator)) : null,
    payable: false, taxLines: [], placeOfSupply: '', taxCode: '', taxNote: '', creditNotes: [], appliedCredit: [],
    ...online.onInvoice[i.id],
  }
}

const invoices = (db: Database, rows: Stored[], query: Record<string, string>) => {
  const views = rows.map((i) => invoiceView(db, i))
  return ok(queryList(views, query, {
    text: (i) => `${i.number ?? ''} ${i.teamName}`,
    filters: { status: (i) => (query.status === 'overdue' && i.overdue ? 'overdue' : i.status), teamId: (i) => i.teamId },
    sorts: { createdAt: (i) => i.createdAt, number: (i) => i.number, dueOn: (i) => i.dueOn, total: (i) => i.totalMinor, team: (i) => i.teamName },
  }))
}

const payments = (db: Database, rows: Money[], query: Record<string, string>, administrator: boolean) =>
  ok(queryList(rows.map((p) => paymentView(db, p, administrator)), query, {
    text: (p) => `${p.reference} ${p.invoiceNumber} ${p.teamName}`,
    filters: { status: (p) => p.status, kind: (p) => p.kind },
    sorts: { createdAt: (p) => p.createdAt, paidOn: (p) => p.paidOn, amount: (p) => p.amountMinor, team: (p) => p.teamName },
  }))

function balances(db: Database, teamId?: string) {
  const found = new Map<string, { currency: string; outstandingMinor: number; overdueMinor: number; receivedMinor: number }>()
  for (const stored of db.billing.invoices) {
    if (!stored.number || (teamId && stored.teamId !== teamId)) continue
    const view = invoiceView(db, stored)
    const b = found.get(view.currency) ?? { currency: view.currency, outstandingMinor: 0, overdueMinor: 0, receivedMinor: 0 }
    b.outstandingMinor += view.outstandingMinor
    if (view.overdue) b.overdueMinor += view.outstandingMinor
    b.receivedMinor += view.paidMinor - view.refundedMinor
    found.set(view.currency, b)
  }
  return [...found.values()]
}

const planView = (db: Database, p: Database['billing']['plans'][number], count = true) => ({
  ...p,
  subscribers: count ? db.billing.subscriptions.filter((s) => s.planId === p.id && s.status === 'active').length : 0,
})

const subscriptionView = (db: Database, s: Database['billing']['subscriptions'][number]): Subscription & { createdAt: string } =>
  ({ ...s, teamName: teamName(db, s.teamId) })

const invoiceOf = (db: Database, id: string) => db.billing.invoices.find((i) => i.id === id) ?? missing()
const paymentOf = (db: Database, id: string) => db.billing.payments.find((p) => p.id === id) ?? missing()

function whole(value: unknown, field: string) {
  if (!Number.isInteger(value) || (value as number) < 0) invalid(field, 'Enter an amount of zero or more.')
  return value as number
}

function planInput(context: Context, except?: string) {
  const { db, body } = context
  const code = word(body.code, 'code', 'a code', 40)
  if (db.billing.plans.some((p) => p.id !== except && p.code === code)) invalid('code', 'Another plan has this code.')
  return {
    code, name: word(body.name, 'name', 'a name', 60), description: String(body.description ?? ''), priceMinor: whole(body.priceMinor, 'priceMinor'),
    currency: String(body.currency), interval: body.interval as 'month' | 'year' | 'once', features: body.features as string[],
    limits: (body.limits ?? {}) as Record<string, number>, trialDays: Number(body.trialDays ?? 0), active: body.active === true,
  }
}

function draftInput(body: Record<string, unknown>) {
  const items = body.items as Stored['items']
  if (!items?.length) invalid('items', 'Add from 1 to 100 lines.')
  return {
    currency: String(body.currency), items, taxLabel: String(body.taxLabel ?? ''), taxRateBps: Number(body.taxRateBps),
    dueOn: body.dueOn ? String(body.dueOn) : null, notes: String(body.notes ?? ''),
  }
}

/** Gives an invoice the standing its money gives it. */
function settleInvoice(db: Database, i: Stored) {
  const { totalMinor } = invoiceView(db, i)
  i.status = i.paidMinor === 0 ? 'pending' : i.paidMinor < totalMinor ? 'partially_paid' : i.refundedMinor === i.paidMinor ? 'refunded' : 'paid'
}

function money(context: Context) {
  const { db, body } = context
  const amount = whole(body.amountMinor, 'amountMinor')
  if (amount === 0) invalid('amountMinor', 'Enter an amount above zero.')
  const key = word(body.idempotencyKey, 'idempotencyKey', 'a key', 60)
  return {
    amount,
    before: db.billing.payments.find((p) => p.id === `pay-${key}`),
    made: {
      id: `pay-${key}`, amountMinor: amount, reference: String(body.reference ?? ''), paidOn: String(body.paidOn),
      notes: String(body.notes ?? ''), cancelReason: '', recordedBy: context.me().id, createdAt: now(), provider: 'cash',
    },
  }
}

const settled = (db: Database) => ({
  ...db.billing.settings,
  online: { provider: online.provider, callbackUrl: online.provider && `https://app.example.com/api/v1/billing/${online.provider}/callback` },
})


/** An address of administration: only with the platform's permission. */
const admin = (method: Route[0], path: string, needs: string, handle: Route[2]): Route => [
  method,
  `/admin/billing${path}`,
  (context) => {
    context.me(`platform:${needs}`)
    return handle(context)
  },
]

const query = (context: Context) => context.request.query ?? {}

/** A card as it is saved or being saved. */
const card = (status: 'pending' | 'active', maxAmountMinor: number) => ({
  status, label: status === 'active' ? 'Visa •••• 1111' : '', maxAmountMinor, currency: 'INR', url: status === 'pending' ? 'https://rzp.test/save/1' : '', note: '',
})

export const routes: Route[] = [
  ['GET', '/billing/states', ({ me }) => {
    me()
    return ok({ items: [{ code: '27', name: 'Maharashtra' }, { code: '29', name: 'Karnataka' }] })
  }],
  ['GET', '/teams/:id/billing/details', inTeam('billing.subscription.read', ({ team }) =>
    ok(online.details[team.id] ?? { legalName: '', address: '', country: '', state: '', taxId: '' }))],
  ['PUT', '/teams/:id/billing/details', inTeam('billing.details.update', ({ team, body }) => {
    const details = body as unknown as BillingDetails
    if (details.country === 'IN' && details.taxId && !/^\d{2}[A-Z]{5}\d{4}[A-Z][1-9A-Z]Z[0-9A-Z]$/.test(details.taxId)) {
      invalid('taxId', 'Enter a GSTIN of 15 characters, or leave this empty.')
    }
    online.details[team.id] = details
    return ok(details)
  })],
  ['GET', '/teams/:id/billing/autopay', inTeam('billing.subscription.read', () => ok(online.autopay))],
  ['POST', '/teams/:id/billing/autopay', inTeam('billing.details.update', ({ body }) => {
    online.mandate = body
    online.autopay = { ...online.autopay, waiting: card('pending', Number(body.maxAmountMinor)) }
    return ok({ url: 'https://rzp.test/save/1' }, 201)
  })],
  ['POST', '/teams/:id/billing/autopay/check', inTeam('billing.details.update', () => {
    if (online.status === 'paid' && online.autopay.waiting) online.autopay = { ...online.autopay, active: card('active', online.autopay.waiting.maxAmountMinor), waiting: null }
    return ok(online.autopay)
  })],
  ['DELETE', '/teams/:id/billing/autopay', inTeam('billing.details.update', () => {
    online.autopay = { ...online.autopay, active: null, waiting: null }
    return done
  })],
  admin('GET', '/coupons', 'billing.plan.read', () => ok({ items: online.coupons })),
  admin('POST', '/coupons', 'billing.plan.create', ({ body }) => {
    const code = String(body.code).toUpperCase()
    if (online.coupons.some((c) => c.code === code)) invalid('code', 'Another coupon has this code.')
    const made = { ...(body as unknown as Coupon), id: newId('coupon'), code, validUntil: String(body.validUntil) || null, uses: 0, createdAt: now() }
    online.coupons.push(made)
    return ok(made, 201)
  }),
  admin('PATCH', '/coupons/:coupon', 'billing.plan.update', ({ body, params }) => {
    const found = online.coupons.find((c) => c.id === params[0]) ?? missing()
    Object.assign(found, { description: body.description, maxUses: body.maxUses, validUntil: String(body.validUntil) || null, active: body.active })
    return ok(found)
  }),

  ['GET', '/billing/currencies', ({ me }) => {
    me()
    return ok({ items: currencies })
  }],
  ['GET', '/billing/plans', ({ db, me }) => {
    me()
    return ok({ items: db.billing.plans.filter((p) => p.active).map((p) => planView(db, p, false)) })
  }],

  ['GET', '/teams/:id/billing', inTeam('billing.subscription.read', ({ db, team, can }) => {
    const running = db.billing.subscriptions.find((s) => s.teamId === team.id && s.status === 'active')
    return ok({
      subscription: running ? { ...subscriptionView(db, running), teamName: '' } : null,
      balances: can.has('team:billing.invoice.read') ? balances(db, team.id) : null,
      credit: can.has('team:billing.invoice.read') ? online.credit : null,
      usage: usage(db, team),
    })
  })],
  ['GET', '/teams/:id/billing/invoices', inTeam('billing.invoice.read', (context) =>
    invoices(context.db, context.db.billing.invoices.filter((i) => i.teamId === context.team.id && i.number), query(context)))],
  ['GET', '/teams/:id/billing/invoices/:invoice', inTeam('billing.invoice.read', ({ db, team, can, params }) => {
    const found = db.billing.invoices.find((i) => i.id === params[1] && i.teamId === team.id && i.number) ?? missing()
    const view = detail(db, found, can.has('team:billing.payment.read'), false)
    return ok({ ...view, payable: online.provider !== '' && can.has('team:billing.payment.create') && view.outstandingMinor > view.pendingMinor })
  })],
  ['POST', '/teams/:id/billing/invoices/:invoice/pay', inTeam('billing.payment.create', ({ db, team, params }) => {
    if (!db.billing.invoices.some((i) => i.id === params[1] && i.teamId === team.id && i.number)) missing()
    return ok({ checkoutId: 'co-1', url: `https://rzp.test/pay/${params[1]}` }, 201)
  })],
  ['POST', '/teams/:id/billing/checkouts/:checkout/check', inTeam('billing.payment.create', ({ params }) => {
    online.asked++
    return ok({ id: params[1], invoiceId: 'inv-1', status: online.status, amountMinor: 3800, currency: 'USD' })
  })],
  ['GET', '/teams/:id/billing/payments', inTeam('billing.payment.read', (context) =>
    payments(context.db, context.db.billing.payments.filter((p) => p.teamId === context.team.id), query(context), false))],

  admin('GET', '/summary', 'billing.invoice.read', ({ db }) => ok({ balances: balances(db) })),
  admin('GET', '/unapplied', 'billing.payment.read', () => ok({ items: online.unapplied })),
  admin('POST', '/unapplied/:checkout/return', 'billing.payment.update', ({ params }) => {
    const found = online.unapplied.find((u) => u.id === params[0]) ?? missing()
    found.status = 'returning'
    return done
  }),
  admin('GET', '/teams', 'billing.subscription.read', (context) => {
    const { db } = context
    const rows = db.teams.filter((t) => !t.archivedAt).map((t) => {
      const running = db.billing.subscriptions.find((s) => s.teamId === t.id && s.status === 'active')
      return { id: t.id, name: t.name, ownerName: userName(db, t.ownerId), planName: running?.planName ?? '', subscriptionId: running?.id ?? null }
    })
    return ok(queryList(rows, query(context), { text: (t) => t.name, sorts: { name: (t) => t.name } }))
  }),

  admin('GET', '/plans', 'billing.plan.read', ({ db }) => ok({ items: db.billing.plans.map((p) => planView(db, p)) })),
  admin('POST', '/plans', 'billing.plan.create', (context) => {
    const made = { id: newId('plan'), ...planInput(context) }
    context.db.billing.plans.push(made)
    return ok(planView(context.db, made), 201)
  }),
  admin('PATCH', '/plans/:plan', 'billing.plan.update', (context) => {
    const plan = context.db.billing.plans.find((p) => p.id === context.params[0]) ?? missing()
    Object.assign(plan, planInput(context, plan.id), { code: plan.code })
    return ok(planView(context.db, plan))
  }),

  admin('GET', '/subscriptions', 'billing.subscription.read', (context) =>
    ok(queryList(context.db.billing.subscriptions.map((s) => subscriptionView(context.db, s)), query(context), {
      text: (s) => s.teamName,
      filters: { status: (s) => s.status },
      sorts: { createdAt: (s) => s.createdAt, team: (s) => s.teamName, periodEnd: (s) => s.periodEnd },
    }))),
  admin('POST', '/subscriptions', 'billing.subscription.update', ({ db, body }) => {
    const team = db.teams.find((t) => t.id === body.teamId) ?? invalid('teamId', 'Choose a team.')
    const plan = db.billing.plans.find((p) => p.id === body.planId && p.active) ?? invalid('planId', 'Choose a plan that is on offer.')
    const running = db.billing.subscriptions.find((s) => s.teamId === team.id && s.status === 'active')
    if (running?.planId === plan.id) refuse(409, 'This team is on this plan already.')
    if (running) Object.assign(running, { status: 'cancelled', cancelledAt: now() })
    const start = String(body.startsOn || today())
    const coupon = body.couponCode ? online.coupons.find((c) => c.code === String(body.couponCode).toUpperCase() && c.active) ?? invalid('couponCode', 'There is no such coupon on offer.') : null
    const trial = !running && !body.withoutTrial && plan.trialDays > 0 ? new Date(Date.now() + plan.trialDays * 86_400_000).toISOString().slice(0, 10) : null
    const made = {
      trialEndsOn: trial, couponCode: coupon?.code ?? '', discountBps: coupon?.percentBps ?? 0, discountMinor: coupon?.amountMinor ?? 0, discountLeft: coupon?.periods ?? null,
      id: newId('sub'), teamId: team.id, planId: plan.id, planName: plan.name, status: 'active' as const, priceMinor: plan.priceMinor,
      currency: plan.currency, interval: plan.interval, startedOn: start, periodStart: start, periodEnd: null, cancelledAt: null, createdAt: now(),
    }
    db.billing.subscriptions.push(made)
    return ok(subscriptionView(db, made), 201)
  }),
  admin('POST', '/subscriptions/:subscription/cancel', 'billing.subscription.update', ({ db, params }) => {
    const found = db.billing.subscriptions.find((s) => s.id === params[0]) ?? missing()
    if (found.status !== 'active') refuse(409, 'This subscription has ended already.')
    Object.assign(found, { status: 'cancelled', cancelledAt: now() })
    return done
  }),

  admin('GET', '/invoices', 'billing.invoice.read', (context) => invoices(context.db, context.db.billing.invoices, query(context))),
  admin('POST', '/invoices', 'billing.invoice.create', ({ db, body }) => {
    const team = db.teams.find((t) => t.id === body.teamId) ?? invalid('teamId', 'Choose a team.')
    const made: Stored = {
      id: newId('inv'), number: null, teamId: team.id, status: 'draft', paidMinor: 0, refundedMinor: 0, issuedAt: null, createdAt: now(),
      periodStart: null, periodEnd: null, billedTo: { name: '' }, billedFrom: { name: '' }, ...draftInput(body),
    }
    db.billing.invoices.push(made)
    return ok(detail(db, made, true, true), 201)
  }),
  admin('GET', '/invoices/:invoice', 'billing.invoice.read', ({ db, params }) => ok(detail(db, invoiceOf(db, params[0]), true, true))),
  admin('PATCH', '/invoices/:invoice', 'billing.invoice.update', ({ db, params, body }) => {
    const found = invoiceOf(db, params[0])
    if (found.status !== 'draft') refuse(409, 'Only a draft can be changed. Cancel this invoice and write another.')
    Object.assign(found, draftInput(body))
    return ok(detail(db, found, true, true))
  }),
  admin('POST', '/invoices/:invoice/issue', 'billing.invoice.update', ({ db, params }) => {
    const found = invoiceOf(db, params[0])
    if (found.status !== 'draft') refuse(409, 'This invoice has been issued or cancelled already.')
    const numbered = db.billing.invoices.filter((i) => i.number).length + 1
    Object.assign(found, {
      status: 'pending', number: `INV-2026-${String(numbered).padStart(6, '0')}`, issuedAt: now(), dueOn: found.dueOn ?? '2036-01-01',
      billedTo: { name: teamName(db, found.teamId) }, billedFrom: db.billing.settings.seller,
    })
    return ok(detail(db, found, true, true))
  }),
  admin('POST', '/invoices/:invoice/cancel', 'billing.invoice.update', ({ db, params }) => {
    const found = invoiceOf(db, params[0])
    if (found.status === 'cancelled') refuse(409, 'This invoice is cancelled already.')
    if (found.paidMinor !== found.refundedMinor || pendingOn(db, found.id) > 0) {
      refuse(409, 'Money is held or awaited against this invoice. Refund or cancel its payments first.')
    }
    found.status = 'cancelled'
    return ok(detail(db, found, true, true))
  }),
  admin('POST', '/invoices/:invoice/payments', 'billing.payment.create', (context) => {
    const { db, params, body } = context
    const found = invoiceOf(db, params[0])
    const { amount, before, made } = money(context)
    if (before) return ok(paymentView(db, before, true), 201)
    const view = invoiceView(db, found)
    if (view.outstandingMinor === 0) refuse(409, 'Nothing is owed on this invoice.')
    if (amount > view.outstandingMinor - view.pendingMinor) invalid('amountMinor', 'That is more than is left to pay.')
    const payment: Money = {
      ...made, invoiceId: found.id, teamId: found.teamId, kind: 'payment', refundsPaymentId: null, currency: found.currency,
      status: body.status === 'pending' ? 'pending' : 'paid',
    }
    db.billing.payments.push(payment)
    if (payment.status === 'paid') {
      found.paidMinor += amount
      settleInvoice(db, found)
    }
    return ok(paymentView(db, payment, true), 201)
  }),

  admin('GET', '/payments', 'billing.payment.read', (context) => payments(context.db, context.db.billing.payments, query(context), true)),
  admin('POST', '/payments/:payment/settle', 'billing.payment.update', ({ db, params, body }) => {
    const payment = paymentOf(db, params[0])
    if (payment.status !== 'pending') refuse(409, 'This payment is not awaited.')
    payment.status = body.status === 'paid' ? 'paid' : 'failed'
    if (payment.status === 'paid') {
      const invoice = invoiceOf(db, payment.invoiceId)
      invoice.paidMinor += payment.amountMinor
      settleInvoice(db, invoice)
    }
    return ok(paymentView(db, payment, true))
  }),
  admin('POST', '/payments/:payment/cancel', 'billing.payment.update', ({ db, params, body }) => {
    const payment = paymentOf(db, params[0])
    const reason = word(body.reason, 'reason', 'a reason', 300)
    if (payment.status === 'cancelled' || payment.status === 'failed') refuse(409, 'This record is not counted already.')
    if (refundedOf(db, payment.id) > 0) refuse(409, 'Money was refunded from this payment. Cancel those refunds first.')
    const invoice = invoiceOf(db, payment.invoiceId)
    const counted = payment.status !== 'pending'
    Object.assign(payment, { status: 'cancelled', cancelReason: reason })
    if (counted) {
      if (payment.kind === 'payment') invoice.paidMinor -= payment.amountMinor
      else {
        invoice.refundedMinor -= payment.amountMinor
        paymentOf(db, payment.refundsPaymentId!).status = 'paid'
      }
      settleInvoice(db, invoice)
    }
    return ok(paymentView(db, payment, true))
  }),
  admin('POST', '/payments/:payment/refund', 'billing.payment.update', (context) => {
    const { db, params } = context
    const payment = paymentOf(db, params[0])
    const { amount, before, made } = money(context)
    if (before) return ok(paymentView(db, before, true), 201)
    if (payment.kind !== 'payment' || payment.status !== 'paid') refuse(409, 'Only a payment that was received can be refunded.')
    const left = payment.amountMinor - refundedOf(db, payment.id)
    if (amount > left) invalid('amountMinor', 'That is more than can be refunded.')
    const status = providerOf(payment) === 'cash' ? 'paid' : online.refundsAre
    const refund: Money = {
      ...made, invoiceId: payment.invoiceId, teamId: payment.teamId, kind: 'refund', refundsPaymentId: payment.id,
      provider: providerOf(payment), currency: payment.currency, status,
    }
    db.billing.payments.push(refund)
    if (status !== 'paid') return ok(paymentView(db, refund, true), 201)
    if (amount === left) payment.status = 'refunded'
    const invoice = invoiceOf(db, payment.invoiceId)
    invoice.refundedMinor += amount
    settleInvoice(db, invoice)
    return ok(paymentView(db, refund, true), 201)
  }),

  admin('GET', '/settings', 'settings.settings.read', ({ db }) => ok(settled(db))),
  admin('PUT', '/settings', 'settings.settings.update', ({ db, body }) => {
    db.billing.settings = body as Database['billing']['settings']
    return ok(settled(db))
  }),
]

// What the stand-in's data holds of billing, checked against billing's own shapes.
declare module '@/test/fake-api/data' {
  interface BillingData extends Seeded {}
}
type Seeded = z.infer<typeof seeded>
export const seeded = z.object({
    plans: z.array(s.plan.omit({ subscribers: true })),
    subscriptions: z.array(s.subscription.omit({ teamName: true }).extend({ createdAt: moment })),
    /** The sums are worked out from the lines and what was received. */
    invoices: z.array(s.invoiceDetail.pick({
      id: true, number: true, teamId: true, status: true, currency: true, taxLabel: true, taxRateBps: true, paidMinor: true,
      refundedMinor: true, issuedAt: true, dueOn: true, createdAt: true, periodStart: true, periodEnd: true, notes: true,
      billedTo: true, billedFrom: true,
    }).extend({ items: z.array(z.object({ description: z.string(), quantity: z.number(), unitAmountMinor: z.number() })) })),
    payments: z.array(s.payment.omit({ invoiceNumber: true, teamName: true, refundedMinor: true })),
    settings: s.billingSettings,
  })
seeded.parse((raw as { billing: unknown }).billing)

planning.nameOf = (db, teamId) => db.billing.subscriptions.find((x: { teamId: string; status: string }) => x.teamId === teamId && x.status === 'active')?.planName ?? ''
planning.ended = (db, teamId) => {
  for (const x of db.billing.subscriptions) if (x.teamId === teamId) x.status = 'cancelled'
}
planning.offered = (db) => db.billing.plans.map(({ id, name }: { id: string; name: string }) => ({ id, name }))
planning.money = (may) => (may ? [{ currency: 'USD', receivedMinor: 12000, awaitedMinor: 500, refundedMinor: 0 }] : null)

finders.invoices = ({ db, me, request }) => {
  const self = me()
  const words = String(request.query?.q ?? '').trim().toLowerCase()
  const all = (db.roles.find((r) => r.id === self.roleId)?.permissions ?? []).includes('platform:billing.invoice.read')
  const readable = new Set(db.teams.filter((t) => held(t, self.id).includes('team:billing.invoice.read')).map((t) => t.id))
  if (!featureOn('billing')) return []
  return (db.billing.invoices as Stored[])
    .filter((i) => all || (readable.has(i.teamId) && i.number))
    .map((i) => invoiceView(db, i))
    .filter((i) => [i.number, i.teamName].some((text) => text?.toLowerCase().includes(words)))
    .slice(0, 5)
    .map(({ id, number, teamId, teamName, status, totalMinor, currency }) => ({ id, number, teamId, teamName, status, totalMinor, currency, administration: all }))
}
