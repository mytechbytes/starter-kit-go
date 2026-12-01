// Paying online and plan limits. In data.json Design (t1) owes USD 37.82 on one invoice and is on the Team plan; the
// administrator (u1) owns it and the manager (u2) is its Team Admin, who may only look at the platform's billing.
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { leaving } from '@/features/security/connection-rows'

import { online } from './fake'
import { fakeServer } from '@/test/fake-api/server'
import { answer, click, open, press, type, where } from '@/test/render'

const group = (name: string) => screen.findByRole('group', { name })
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const invoice = '/teams/t1/billing/invoices/inv-1'

function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  return (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body as Record<string, unknown>)
}

afterEach(() => vi.restoreAllMocks())

describe('paying online', () => {
  it('sends the payer to the provider’s page', async () => {
    const to = vi.spyOn(leaving, 'to').mockImplementation(() => {})
    open(invoice, 'manager')
    click(await screen.findByRole('button', { name: 'Pay online' }))
    await waitFor(() => expect(to).toHaveBeenCalledWith('https://rzp.test/pay/inv-1'))
  })

  it('is not offered where no provider is set up', async () => {
    online.provider = ''
    open(invoice)
    await screen.findByRole('heading', { name: 'Invoice INV-2026-000001' })
    expect(screen.queryByRole('button', { name: 'Pay online' })).toBeNull()
  })

  it('asks the server what became of it, whatever the address says', async () => {
    open(`${invoice}?checkout=co-1&razorpay_payment_link_status=paid`)
    const again = await screen.findByRole('button', { name: 'Check again' })
    screen.getByText('Waiting to hear from the payment provider.')
    online.status = 'paid'
    await waitFor(() => expect((again as HTMLButtonElement).disabled).toBe(false))
    click(again)
    await screen.findByText('Thank you. Your payment is received.')
    press('Close')
    await waitFor(() => expect(where()).toBe(invoice))
    expect(screen.queryByText('Thank you. Your payment is received.')).toBeNull()
  })

  it('says when the money could not be used', async () => {
    online.status = 'unapplied'
    open(`${invoice}?checkout=co-1`)
    await screen.findByText(/this invoice could not take it/)
  })
})

describe('money that moved online', () => {
  it('is refunded through the provider, and cannot be cancelled or settled by hand', async () => {
    online.paidOnline = ['pay-1']
    online.refundsAre = 'pending'
    const bodies = watch()
    open('/admin/billing/invoices/inv-1')
    await screen.findByText('Online payment')
    click(await screen.findByRole('button', { name: 'Actions for the payment of USD 20.00' }))
    await screen.findByRole('menuitem', { name: 'Refund online' })
    expect(screen.queryByRole('menuitem', { name: /Cancel record|Record a refund|Mark as/ })).toBeNull()
    click(screen.getByRole('menuitem', { name: 'Refund online' }))
    const form = await dialog('Refund online')
    expect(within(form).queryByLabelText('Date')).toBeNull()
    type('Amount (USD)', '5')
    click(within(form).getByRole('button', { name: 'Refund' }))
    await screen.findByText('USD 5.00 is on its way back.')
    expect(bodies('POST', '/admin/billing/payments/pay-1/refund')[0]).toMatchObject({ amountMinor: 500 })
  })

  it('waits for an administrator when it is on no invoice', async () => {
    online.unapplied = [{
      id: 'co-9', invoiceId: 'inv-1', invoiceNumber: 'INV-2026-000001', teamId: 't1', teamName: 'Design', status: 'unapplied',
      amountMinor: 4900, currency: 'USD', provider: 'razorpay', providerPaymentId: 'pay_stray', note: 'less than this was owed on the invoice',
      receivedAt: '2026-11-28T10:00:00Z',
    }]
    open('/admin/billing')
    const item = await group('Design · INV-2026-000001')
    within(item).getByText('Less than this was owed on the invoice.')
    click(within(item).getByRole('button', { name: 'Give back USD 49.00 to Design' }))
    await answer('Give back')
    await screen.findByText('The money is being given back.')
    await waitFor(() => within(screen.getByRole('group', { name: 'Design · INV-2026-000001' })).getByText('On its way back'))
  })

  it('is only looked at by one who may not change payments', async () => {
    online.unapplied = [{
      id: 'co-9', invoiceId: 'inv-1', invoiceNumber: 'INV-2026-000001', teamId: 't1', teamName: 'Design', status: 'unapplied',
      amountMinor: 4900, currency: 'USD', provider: 'razorpay', providerPaymentId: 'pay_stray', note: '', receivedAt: '2026-11-28T10:00:00Z',
    }]
    open('/admin/billing', 'manager')
    const item = await group('Design · INV-2026-000001')
    expect(within(item).queryByRole('button')).toBeNull()
  })
})

describe('plan limits', () => {
  it('are set with a plan, and left out where empty', async () => {
    const bodies = watch()
    open('/admin/billing/plans')
    click(await screen.findByRole('button', { name: 'Edit Team' }))
    await dialog('Change Team')
    const members = screen.getByLabelText('Most: Members') as HTMLInputElement
    expect(members.value).toBe('25')
    type('Most: Members', '0')
    press('Save')
    await screen.findByText('Enter 1 or more, or leave it empty.')
    type('Most: Members', '10')
    type('Most: API keys', '0')
    press('Save')
    await screen.findByText('Saved the plan Team.')
    expect(bodies('PATCH', '/admin/billing/plans/plan-team')[0].limits).toEqual({ members: 10, apiKeys: 0 })
    await screen.findByText(/Members: up to 10 · API keys: up to 0/)
  })

  it('apply to teams on no plan from the settings, which say how to set up online payments', async () => {
    const bodies = watch()
    open('/admin/billing/settings')
    await screen.findByText('https://app.example.com/api/v1/billing/razorpay/callback')
    type('Most: Members', '3')
    press('Save')
    await screen.findByText('The billing settings are saved.')
    const sent = bodies('PUT', '/admin/billing/settings')[0]
    expect(sent.freeLimits).toEqual({ members: 3 })
    expect(sent).not.toHaveProperty('online')
  })
})
