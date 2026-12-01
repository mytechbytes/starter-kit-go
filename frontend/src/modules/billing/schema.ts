// The shapes of what is sent and received about billing. Amounts are whole numbers of a currency's smallest unit; days
// are "2026-11-28".
import { moment } from '@/api/schema'
import { z } from '@/lib/zod'

const amount = z.number().int()
const calendarDay = z.string().regex(/^\d{4}-\d{2}-\d{2}$/)

export const currencyChoice = z.object({ code: z.string(), name: z.string(), digits: z.number() })

export const planInterval = z.enum(['month', 'year', 'once'])

/** How many a team may have of each: members, apiKeys, webhooks, roles. What is left out is not limited. */
export const limits = z.record(z.string(), z.number())

export const usage = z.object({ what: z.string(), used: z.number(), limit: z.number().nullable() })

export const plan = z.object({
  id: z.string(),
  code: z.string(),
  name: z.string(),
  description: z.string(),
  priceMinor: amount,
  currency: z.string(),
  interval: planInterval,
  features: z.array(z.string()),
  limits,
  /** How long a team's first plan is free; 0 for no trial. */
  trialDays: z.number(),
  active: z.boolean(),
  /** Teams on it; 0 for those who may not know. */
  subscribers: z.number(),
})

export const subscription = z.object({
  id: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  planId: z.string(),
  planName: z.string(),
  status: z.enum(['active', 'cancelled']),
  priceMinor: amount,
  currency: z.string(),
  interval: planInterval,
  startedOn: calendarDay,
  periodStart: calendarDay,
  /** The day it is next billed; null for a plan paid once. */
  periodEnd: calendarDay.nullable(),
  cancelledAt: moment.nullable(),
  /** The day a free trial ends. */
  trialEndsOn: calendarDay.nullable(),
  /** The discount agreed: empty, and zeros, without one. discountLeft is how many invoices it still applies to; null for all. */
  couponCode: z.string(),
  discountBps: z.number(),
  discountMinor: amount,
  discountLeft: z.number().nullable(),
})

export const coupon = z.object({
  id: z.string(),
  code: z.string(),
  description: z.string(),
  percentBps: z.number(),
  amountMinor: amount,
  currency: z.string(),
  periods: z.number().nullable(),
  maxUses: z.number().nullable(),
  validUntil: calendarDay.nullable(),
  active: z.boolean(),
  uses: z.number(),
  createdAt: moment,
})
export type Coupon = z.infer<typeof coupon>
export type CouponInput = Omit<Coupon, 'id' | 'uses' | 'createdAt' | 'validUntil'> & { validUntil: string }

export const invoiceStatus = z.enum(['draft', 'pending', 'partially_paid', 'paid', 'refunded', 'cancelled'])

export const invoice = z.object({
  id: z.string(),
  /** Given when issued. */
  number: z.string().nullable(),
  teamId: z.string(),
  teamName: z.string(),
  status: invoiceStatus,
  overdue: z.boolean(),
  currency: z.string(),
  subtotalMinor: amount,
  discountMinor: amount,
  discountLabel: z.string(),
  taxLabel: z.string(),
  taxRateBps: z.number(),
  taxMinor: amount,
  totalMinor: amount,
  paidMinor: amount,
  refundedMinor: amount,
  /** Promised and not yet received. */
  pendingMinor: amount,
  /** What credit notes took off what is owed. */
  creditedMinor: amount,
  outstandingMinor: amount,
  issuedAt: moment.nullable(),
  dueOn: calendarDay.nullable(),
  periodStart: calendarDay.nullable(),
  periodEnd: calendarDay.nullable(),
  createdAt: moment,
})

export const payment = z.object({
  id: z.string(),
  invoiceId: z.string(),
  invoiceNumber: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  kind: z.enum(['payment', 'refund']),
  refundsPaymentId: z.string().nullable(),
  provider: z.string(),
  status: z.enum(['pending', 'paid', 'failed', 'refunded', 'cancelled']),
  amountMinor: amount,
  /** Of a payment, what has been given back. */
  refundedMinor: amount,
  currency: z.string(),
  reference: z.string(),
  paidOn: calendarDay,
  /** These three are empty for a team: they are the administrators'. */
  notes: z.string(),
  cancelReason: z.string(),
  recordedBy: z.string(),
  createdAt: moment,
})

export const party = z.object({
  name: z.string(),
  contact: z.string().optional(),
  email: z.string().optional(),
  address: z.string().optional(),
  taxId: z.string().optional(),
  country: z.string().optional(),
  /** In India, the GST code of the state. */
  state: z.string().optional(),
})

export const invoiceDetail = invoice.extend({
  notes: z.string(),
  billedTo: party,
  billedFrom: party,
  items: z.array(z.object({ description: z.string(), quantity: z.number(), unitAmountMinor: amount, amountMinor: amount })),
  /** Null for someone who may not see payments. */
  payments: z.array(payment).nullable(),
  /** The one asking can pay what is left online now. */
  payable: z.boolean(),
  /** The parts of the tax, where it has parts, and what GST has said on the document. */
  taxLines: z.array(z.object({ label: z.string(), rateBps: z.number(), minor: amount })),
  placeOfSupply: z.string(),
  taxCode: z.string(),
  taxNote: z.string(),
  /** Made against this invoice. */
  creditNotes: z.array(z.object({
    id: z.string(), number: z.string(), totalMinor: amount, taxMinor: amount, forgivenMinor: amount, balanceMinor: amount,
    currency: z.string(), reason: z.string(), issuedAt: moment,
  })),
  /** Credit brought to it. */
  appliedCredit: z.array(z.object({ creditNoteNumber: z.string(), amountMinor: amount })),
})

export const checkoutStatus = z.enum(['creating', 'open', 'paid', 'expired', 'cancelled', 'failed', 'unapplied', 'returning', 'returned'])

/** An attempt to pay online. */
export const checkout = z.object({ id: z.string(), invoiceId: z.string(), status: checkoutStatus, amountMinor: amount, currency: z.string() })

/** Money received online that is on no invoice. */
export const unappliedMoney = z.object({
  id: z.string(),
  invoiceId: z.string(),
  invoiceNumber: z.string(),
  teamId: z.string(),
  teamName: z.string(),
  status: z.enum(['unapplied', 'returning']),
  amountMinor: amount,
  currency: z.string(),
  provider: z.string(),
  providerPaymentId: z.string(),
  note: z.string(),
  receivedAt: moment,
})

export const balance = z.object({ currency: z.string(), outstandingMinor: amount, overdueMinor: amount, receivedMinor: amount })

export const teamBilling = z.object({
  subscription: subscription.nullable(),
  /** Null for someone who may not see invoices. Received counts from 1 January. */
  balances: z.array(balance).nullable(),
  usage: z.array(usage),
  /** To be used on later invoices; null for someone who may not see invoices. */
  credit: z.array(z.object({ currency: z.string(), amountMinor: amount })).nullable(),
})

/** Who a team is billed as. */
export const billingDetails = z.object({ legalName: z.string(), address: z.string(), country: z.string(), state: z.string(), taxId: z.string() })
export type BillingDetails = z.infer<typeof billingDetails>

export const gstState = z.object({ code: z.string(), name: z.string() })

const savedCard = z.object({
  status: z.enum(['creating', 'pending', 'active', 'removing', 'failed', 'removed']),
  label: z.string(),
  maxAmountMinor: amount,
  currency: z.string(),
  /** The provider's page to save the card on, for those who may. */
  url: z.string(),
  note: z.string(),
})
export const autopay = z.object({ available: z.boolean(), active: savedCard.nullable(), waiting: savedCard.nullable() })
export type Autopay = z.infer<typeof autopay>

export const billingTeam = z.object({
  id: z.string(),
  name: z.string(),
  ownerName: z.string(),
  planName: z.string(),
  subscriptionId: z.string().nullable(),
})

export const billingSettings = z.object({
  currency: z.string(),
  dueDays: z.number(),
  tax: z.object({
    label: z.string(),
    rateBps: z.number(),
    /** One rate on every invoice, or India's GST by where the parties are. */
    mode: z.enum(['', 'single', 'gst']),
    sac: z.string(),
    exportNote: z.string(),
  }),
  seller: party,
  /** What limits a team that is on no plan. */
  freeLimits: limits,
})

/** The settings as answered: with whether money can be taken online, which is set up on the server. */
export const billingSettingsNow = billingSettings.extend({ online: z.object({ provider: z.string(), callbackUrl: z.string() }) })

export type CurrencyChoice = z.infer<typeof currencyChoice>
export type Plan = z.infer<typeof plan>
export type PlanInterval = z.infer<typeof planInterval>
export type Subscription = z.infer<typeof subscription>
export type Invoice = z.infer<typeof invoice>
export type InvoiceStatus = z.infer<typeof invoiceStatus>
export type InvoiceDetail = z.infer<typeof invoiceDetail>
export type Payment = z.infer<typeof payment>
export type Balance = z.infer<typeof balance>
export type TeamBilling = z.infer<typeof teamBilling>
export type BillingTeam = z.infer<typeof billingTeam>
export type BillingSettings = z.infer<typeof billingSettings>
export type BillingSettingsNow = z.infer<typeof billingSettingsNow>
export type Usage = z.infer<typeof usage>
export type Limits = z.infer<typeof limits>
export type Checkout = z.infer<typeof checkout>
export type CheckoutStatus = z.infer<typeof checkoutStatus>
export type UnappliedMoney = z.infer<typeof unappliedMoney>

/** Money taken, as the dashboard shows it: one entry for each currency. */
export const dashboardMoney = z.array(z.object({ currency: z.string(), receivedMinor: z.number(), awaitedMinor: z.number(), refundedMinor: z.number() }))
export type DashboardMoney = z.infer<typeof dashboardMoney>
