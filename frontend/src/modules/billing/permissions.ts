// What billing asks permission for: of the platform, and in a team.
export const billingMay = {
  viewPlans: 'platform:billing.plan.read',
  createPlans: 'platform:billing.plan.create',
  updatePlans: 'platform:billing.plan.update',
  viewSubscriptions: 'platform:billing.subscription.read',
  updateSubscriptions: 'platform:billing.subscription.update',
  viewInvoices: 'platform:billing.invoice.read',
  createInvoices: 'platform:billing.invoice.create',
  updateInvoices: 'platform:billing.invoice.update',
  viewPayments: 'platform:billing.payment.read',
  createPayments: 'platform:billing.payment.create',
  updatePayments: 'platform:billing.payment.update',
} as const

export const billingTeamMay = {
  viewSubscription: 'team:billing.subscription.read',
  viewInvoices: 'team:billing.invoice.read',
  viewPayments: 'team:billing.payment.read',
  payInvoices: 'team:billing.payment.create',
  changeBilling: 'team:billing.details.update',
} as const

/** The flag that switches billing on and off. */
export const billingFlag = 'billing'
