// The requests about billing.
import { request } from '@/api/client'
import { apiUrl } from '@/api/config'
import { at, id, listQuery } from '@/api/query'
import { listOf, itemsOf } from '@/api/schema'
import type { ListParams } from '@/data/source'
import { currentLanguage } from '@/lib/i18n'
import { z } from '@/lib/zod'

import * as s from './schema'

export * from './schema'

export interface PlanInput {
  code: string
  name: string
  description: string
  priceMinor: number
  currency: string
  interval: s.PlanInterval
  features: string[]
  limits: s.Limits
  trialDays: number
  active: boolean
}

export interface InvoiceInput {
  teamId: string
  currency: string
  items: { description: string; quantity: number; unitAmountMinor: number }[]
  taxRateBps: number
  taxLabel: string
  /** Empty for the usual number of days after issue. */
  dueOn: string
  notes: string
}

/** Money received or given back. `idempotencyKey` is made once for each record: sent twice, it records once. */
export interface MoneyInput {
  amountMinor: number
  paidOn: string
  reference: string
  notes: string
  idempotencyKey: string
}

const bill = (teamId: string, rest = '') => at(teamId, `/billing${rest}`)

/** What billing offers anyone, and what a team may see of its own. */
// A link the browser follows itself carries no header saying what the screens are read in, so the address does.
const inReadersLanguage = (path: string) => `${apiUrl}${path}?language=${encodeURIComponent(currentLanguage())}`

export const billingApi = {
  currencies: async () => (await request('GET', '/billing/currencies', itemsOf(s.currencyChoice))).items,
  offered: async () => (await request('GET', '/billing/plans', itemsOf(s.plan))).items,
  summary: (teamId: string) => request('GET', bill(teamId), s.teamBilling),
  invoices: (teamId: string, params: ListParams) => request('GET', bill(teamId, '/invoices'), listOf(s.invoice), { query: listQuery(params) }),
  invoice: (teamId: string, invoiceId: string) => request('GET', bill(teamId, `/invoices/${id(invoiceId)}`), s.invoiceDetail),
  payments: (teamId: string, params: ListParams) => request('GET', bill(teamId, '/payments'), listOf(s.payment), { query: listQuery(params) }),
  /** Answers with a page of the payment provider, to send the browser to. */
  pay: (teamId: string, invoiceId: string) =>
    request('POST', bill(teamId, `/invoices/${id(invoiceId)}/pay`), z.object({ checkoutId: z.string(), url: z.string() })),
  check: (teamId: string, checkoutId: string) => request('POST', bill(teamId, `/checkouts/${id(checkoutId)}/check`), s.checkout),
  /** The address the browser itself opens to save the document, in the language of the screens. */
  documentUrl: (teamId: string, invoiceId: string) => inReadersLanguage(bill(teamId, `/invoices/${id(invoiceId)}/pdf`)),
  creditNoteUrl: (teamId: string, noteId: string) => inReadersLanguage(bill(teamId, `/credit-notes/${id(noteId)}/pdf`)),
  states: async () => (await request('GET', '/billing/states', itemsOf(s.gstState))).items,
  details: (teamId: string) => request('GET', bill(teamId, '/details'), s.billingDetails),
  saveDetails: (teamId: string, body: s.BillingDetails) => request('PUT', bill(teamId, '/details'), s.billingDetails, { body }),
  autopay: (teamId: string) => request('GET', bill(teamId, '/autopay'), s.autopay),
  /** Answers with a page of the payment provider, to save a card on. */
  startAutopay: (teamId: string, body: { contact: string; maxAmountMinor: number }) =>
    request('POST', bill(teamId, '/autopay'), z.object({ url: z.string() }), { body }),
  checkAutopay: (teamId: string) => request('POST', bill(teamId, '/autopay/check'), s.autopay),
  removeAutopay: (teamId: string) => request('DELETE', bill(teamId, '/autopay'), null),
}

const admin = (rest: string) => `/admin/billing${rest}`
const anInvoice = (invoiceId: string, rest = '') => admin(`/invoices/${id(invoiceId)}${rest}`)
const aPayment = (paymentId: string, rest: string) => admin(`/payments/${id(paymentId)}${rest}`)

/** Billing as the platform's administrators run it. */
export const billingAdminApi = {
  summary: async () => (await request('GET', admin('/summary'), z.object({ balances: z.array(s.balance) }))).balances,
  teams: (params: ListParams) => request('GET', admin('/teams'), listOf(s.billingTeam), { query: listQuery(params) }),
  plans: async () => (await request('GET', admin('/plans'), itemsOf(s.plan))).items,
  createPlan: (body: PlanInput) => request('POST', admin('/plans'), s.plan, { body }),
  savePlan: (planId: string, body: PlanInput) => request('PATCH', admin(`/plans/${id(planId)}`), s.plan, { body }),
  subscriptions: (params: ListParams) => request('GET', admin('/subscriptions'), listOf(s.subscription), { query: listQuery(params) }),
  subscribe: (body: { teamId: string; planId: string; startsOn: string; couponCode: string; withoutTrial: boolean }) =>
    request('POST', admin('/subscriptions'), s.subscription, { body }),
  coupons: async () => (await request('GET', admin('/coupons'), itemsOf(s.coupon))).items,
  createCoupon: (body: s.CouponInput) => request('POST', admin('/coupons'), s.coupon, { body }),
  saveCoupon: (couponId: string, body: s.CouponInput) => request('PATCH', admin(`/coupons/${id(couponId)}`), s.coupon, { body }),
  creditNoteUrl: (noteId: string) => inReadersLanguage(admin(`/credit-notes/${id(noteId)}/pdf`)),
  cancelSubscription: (subscriptionId: string) => request('POST', admin(`/subscriptions/${id(subscriptionId)}/cancel`), null),
  invoices: (params: ListParams) => request('GET', admin('/invoices'), listOf(s.invoice), { query: listQuery(params) }),
  invoice: (invoiceId: string) => request('GET', anInvoice(invoiceId), s.invoiceDetail),
  createInvoice: (body: InvoiceInput) => request('POST', admin('/invoices'), s.invoiceDetail, { body }),
  saveInvoice: (invoiceId: string, body: InvoiceInput) => request('PATCH', anInvoice(invoiceId), s.invoiceDetail, { body }),
  issue: (invoiceId: string) => request('POST', anInvoice(invoiceId, '/issue'), s.invoiceDetail),
  cancelInvoice: (invoiceId: string) => request('POST', anInvoice(invoiceId, '/cancel'), s.invoiceDetail),
  documentUrl: (invoiceId: string) => inReadersLanguage(anInvoice(invoiceId, '/pdf')),
  payments: (params: ListParams) => request('GET', admin('/payments'), listOf(s.payment), { query: listQuery(params) }),
  record: (invoiceId: string, body: MoneyInput & { currency: string; status: 'paid' | 'pending' }) =>
    request('POST', anInvoice(invoiceId, '/payments'), s.payment, { body }),
  settle: (paymentId: string, status: 'paid' | 'failed') => request('POST', aPayment(paymentId, '/settle'), s.payment, { body: { status } }),
  cancelPayment: (paymentId: string, reason: string) => request('POST', aPayment(paymentId, '/cancel'), s.payment, { body: { reason } }),
  refund: (paymentId: string, body: MoneyInput) => request('POST', aPayment(paymentId, '/refund'), s.payment, { body }),
  unapplied: async () => (await request('GET', admin('/unapplied'), itemsOf(s.unappliedMoney))).items,
  giveBack: (checkoutId: string) => request('POST', admin(`/unapplied/${id(checkoutId)}/return`), null),
  settings: () => request('GET', admin('/settings'), s.billingSettingsNow),
  saveSettings: (body: s.BillingSettings) => request('PUT', admin('/settings'), s.billingSettingsNow, { body }),
}
