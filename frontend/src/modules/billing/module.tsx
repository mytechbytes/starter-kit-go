// Billing: plans, invoices and payments, for teams and for the platform's administrators.
import { BanknoteIcon, PackageIcon, ReceiptTextIcon, RepeatIcon, SlidersHorizontalIcon, TicketPercentIcon, WalletIcon } from 'lucide-react'
import { lazy } from 'react'

import { may as core } from '@/auth/permissions'
import { defineModule } from '@/core/module'
import { msg, tr } from '@/lib/i18n'

import { BillingSection } from './billing-section'
import { MoneyChart, MoneyFigures } from './dashboard'
import { billingFlag as flag, billingMay as may, billingTeamMay as teamMay } from './permissions'
import { invoiceSearch } from './search'

const TeamBillingPage = lazy(() => import('./team-pages').then((m) => ({ default: m.TeamBillingPage })))
const TeamInvoicesPage = lazy(() => import('./team-pages').then((m) => ({ default: m.TeamInvoicesPage })))
const TeamInvoicePage = lazy(() => import('./team-pages').then((m) => ({ default: m.TeamInvoicePage })))
const TeamPaymentsPage = lazy(() => import('./team-pages').then((m) => ({ default: m.TeamPaymentsPage })))
const BillingOverviewPage = lazy(() => import('./admin-pages').then((m) => ({ default: m.BillingOverviewPage })))
const InvoicesPage = lazy(() => import('./admin-pages').then((m) => ({ default: m.InvoicesPage })))
const PaymentsPage = lazy(() => import('./admin-pages').then((m) => ({ default: m.PaymentsPage })))
const AdminInvoicePage = lazy(() => import('./admin-invoice-page'))
const NewInvoicePage = lazy(() => import('./invoice-form').then((m) => ({ default: m.NewInvoicePage })))
const EditInvoicePage = lazy(() => import('./invoice-form').then((m) => ({ default: m.EditInvoicePage })))
const PlansPage = lazy(() => import('./plans-page'))
const CouponsPage = lazy(() => import('./coupons-page'))
const SubscriptionsPage = lazy(() => import('./subscriptions-page'))
const BillingSettingsPage = lazy(() => import('./settings-page'))

export default defineModule({
  name: 'billing',
  screens: [
    { path: '/teams/:teamId/billing', element: <TeamBillingPage />, feature: flag },
    { path: '/teams/:teamId/billing/invoices', element: <TeamInvoicesPage />, feature: flag },
    { path: '/teams/:teamId/billing/invoices/:invoiceId', element: <TeamInvoicePage />, feature: flag },
    { path: '/teams/:teamId/billing/payments', element: <TeamPaymentsPage />, feature: flag },
    { path: '/admin/billing', element: <BillingOverviewPage />, permission: may.viewInvoices, feature: flag },
    { path: '/admin/billing/invoices', element: <InvoicesPage />, permission: may.viewInvoices, feature: flag },
    { path: '/admin/billing/invoices/new', element: <NewInvoicePage />, permission: may.createInvoices, feature: flag },
    { path: '/admin/billing/invoices/:invoiceId', element: <AdminInvoicePage />, permission: may.viewInvoices, feature: flag },
    { path: '/admin/billing/invoices/:invoiceId/edit', element: <EditInvoicePage />, permission: may.updateInvoices, feature: flag },
    { path: '/admin/billing/payments', element: <PaymentsPage />, permission: may.viewPayments, feature: flag },
    { path: '/admin/billing/plans', element: <PlansPage />, permission: may.viewPlans, feature: flag },
    { path: '/admin/billing/coupons', element: <CouponsPage />, permission: may.viewPlans, feature: flag },
    { path: '/admin/billing/subscriptions', element: <SubscriptionsPage />, permission: may.viewSubscriptions, feature: flag },
    { path: '/admin/billing/settings', element: <BillingSettingsPage />, permission: core.viewSettings, feature: flag },
  ],
  menuGroups: [
    {
      id: 'billing',
      label: msg('Billing'),
      icon: ReceiptTextIcon,
      pages: [
        { label: msg('Billing overview'), to: '/admin/billing', icon: WalletIcon, permission: may.viewInvoices, feature: flag },
        { label: msg('Invoices'), to: '/admin/billing/invoices', icon: ReceiptTextIcon, permission: may.viewInvoices, feature: flag },
        { label: msg('Payments'), to: '/admin/billing/payments', icon: BanknoteIcon, permission: may.viewPayments, feature: flag },
        { label: msg('Plans'), to: '/admin/billing/plans', icon: PackageIcon, permission: may.viewPlans, feature: flag },
        { label: msg('Coupons'), to: '/admin/billing/coupons', icon: TicketPercentIcon, permission: may.viewPlans, feature: flag },
        { label: msg('Subscriptions'), to: '/admin/billing/subscriptions', icon: RepeatIcon, permission: may.viewSubscriptions, feature: flag },
        { label: msg('Billing settings'), to: '/admin/billing/settings', icon: SlidersHorizontalIcon, permission: core.viewSettings, feature: flag },
      ],
    },
  ],
  teamTabs: [{ id: 'billing', label: msg('Billing'), feature: flag, shown: (held) => [teamMay.viewSubscription, teamMay.viewInvoices, teamMay.viewPayments].some(held) }],
  settingsSections: [{ before: 'workspace', section: { id: 'billing', label: msg('Billing'), screen: () => <BillingSection />, feature: flag } }],
  panels: [
    { place: 'dashboard-figures', Show: MoneyFigures },
    { place: 'dashboard-charts', Show: MoneyChart },
  ],
  searchKinds: [invoiceSearch],
  teamFacts: [
    {
      id: 'plan',
      label: msg('Plan'),
      cell: (team) => team.planName || '—',
      summary: (team) => (team.planName ? tr('{plan} plan', { plan: team.planName }) : tr('No plan')),
    },
  ],
  names: {
    auditCategories: { billing: msg('Billing') },
    notificationCategories: { billing: msg('Billing') },
    teamEvents: {
    'billing.subscription_started': msg('Plan started'),
    'billing.subscription_cancelled': msg('Plan ended'),
    'billing.invoice_issued': msg('Invoice issued'),
    'billing.invoice_cancelled': msg('Invoice cancelled'),
    'billing.payment_recorded': msg('Payment recorded'),
    'billing.payment_received': msg('Payment received'),
    'billing.payment_failed': msg('Payment failed'),
    'billing.payment_refunded': msg('Payment refunded'),
    'billing.payment_cancelled': msg('Payment cancelled'),
    },
  },
})
