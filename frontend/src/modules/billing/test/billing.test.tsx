// Billing: what a team sees of its own, and what administrators do. In data.json Design (t1) is on the Team plan with
// one invoice partly paid and a draft; the administrator (u1) owns it, the manager (u2) is its Team Admin and may only
// look at the platform's billing, and the viewer (u3) is a Member of it.
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { amountOf, money, percentOf, plainAmount, rateOf } from '@/lib/money'

import { fakeServer } from '@/test/fake-api/server'
import { answer, choose, click, open, press, type, where } from '@/test/render'

const heading = (name: string | RegExp) => screen.findByRole('heading', { name })
const group = (name: string) => screen.findByRole('group', { name })
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
/** A row of a table, by a word in it. */
const row = async (text: string | RegExp) => (await screen.findAllByText(text))[0].closest('tr')!
const field = (label: string) => screen.getByLabelText(label, { selector: 'input' }) as HTMLInputElement
const sum = (label: string) => within(screen.getByRole('table', { name: 'Lines' })).getByText(label).closest('tr')!.textContent

async function act(name: string, action: string) {
  click(await screen.findByRole('button', { name: `Actions for ${name}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}

function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  const bodies = (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body as Record<string, unknown>)
  return { sent, bodies }
}

/** The addresses the browser was asked to save. */
function saved() {
  const addresses: string[] = []
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    if (this.hasAttribute('download')) addresses.push(this.getAttribute('href')!)
  })
  return addresses
}

afterEach(() => vi.restoreAllMocks())

describe('money', () => {
  it('is written with its code, in the places of its currency', () => {
    expect(money(123450, 'USD')).toBe('USD 1,234.50')
    expect(money(-5, 'EUR')).toBe('EUR -0.05')
    expect(money(1500, 'JPY')).toBe('JPY 1,500')
    expect(money(1500, 'KWD')).toBe('KWD 1.500')
    expect(plainAmount(100000000, 'INR')).toBe('1000000.00')
  })

  it('is read without ever becoming a fraction', () => {
    expect(amountOf('0.29', 'USD')).toBe(29)
    expect(amountOf('1,234.5', 'USD')).toBe(123450)
    expect(amountOf('19', 'USD')).toBe(1900)
    expect(amountOf('1500', 'JPY')).toBe(1500)
    expect(amountOf('1.005', 'KWD')).toBe(1005)
    for (const wrong of ['', 'abc', '-1', '1.005', '1.2.3', '1e3', '99999999999999']) expect(amountOf(wrong, 'USD'), wrong).toBeNull()
    expect(amountOf('1.5', 'JPY')).toBeNull()
    expect([rateOf('18'), rateOf('7.5'), rateOf('100'), rateOf('100.01'), rateOf('x')]).toEqual([1800, 750, 10000, null, null])
    expect([percentOf(1800), percentOf(750), percentOf(0), percentOf(10000), percentOf(5)]).toEqual(['18', '7.5', '0', '100', '0.05'])
  })
})

describe("a team's billing", () => {
  it('shows the plan, what is owed and the latest records', async () => {
    open('/teams/t1/billing')
    await heading('Billing')
    within(await group('Current plan')).getByText('Team · USD 49.00 a month')
    within(await group('Billing period')).getByText('Billed again on Dec 01, 2026.')
    within(await group('Payment method')).getByText(/Pay an invoice online from its page/)
    // What the plan allows, with what there is of it.
    within(await group('Members')).getByText('4 of 25')
    within(await group('Webhooks')).getByText('No limit.')
    within(await group('To pay')).getByText('USD 37.82')
    const invoices = within(await screen.findByRole('table', { name: 'Latest invoices' }))
    invoices.getByRole('link', { name: 'INV-2026-000001' })
    // The draft is the administrators' until it is issued, and Support's is Support's.
    expect(invoices.queryByText('Draft')).toBeNull()
    expect(invoices.queryByText('INV-2026-000002')).toBeNull()
    within(await screen.findByRole('table', { name: 'Latest payments' })).getByText('USD 20.00')
    // Offered plans, without the one withdrawn.
    within(screen.getByRole('region', { name: 'Other plans' })).getByText('Business')
    expect(screen.queryByText('Starter')).toBeNull()
  })

  it('opens an invoice, without what administrators wrote, and saves its document', async () => {
    const documents = saved()
    open('/teams/t1/billing/invoices')
    click(await screen.findByRole('link', { name: 'INV-2026-000001' }))
    await heading('Invoice INV-2026-000001')
    expect(sum('Tax 18%')).toContain('USD 8.82')
    expect(sum('To pay')).toContain('USD 37.82')
    const payments = within(screen.getByRole('table', { name: 'Payments' }))
    payments.getByText('R-100')
    expect(screen.queryByText('Paid at the front desk')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Record payment' })).toBeNull()
    expect(screen.queryByRole('button', { name: /^Actions for/ })).toBeNull()
    press('Download PDF')
    await waitFor(() => expect(documents).toEqual(['/api/v1/teams/t1/billing/invoices/inv-1/pdf?language=en']))
  })

  it('finds no draft and no other team’s invoice', async () => {
    open('/teams/t1/billing/invoices/inv-3')
    await screen.findByText('There is nothing at this address.')
  })

  it('is closed to a member, and its tab hidden', async () => {
    open('/teams/t1', 'viewer')
    const tabs = within(await screen.findByRole('navigation', { name: 'Team sections' }))
    expect(tabs.queryByRole('link', { name: 'Billing' })).toBeNull()
    screen.getByRole('navigation', { name: 'Team sections' })
  })

  it('says no to a member who goes there', async () => {
    open('/teams/t1/billing', 'viewer')
    await screen.findByText('You cannot open this page')
  })

  it('is summed up in the settings, for the current team', async () => {
    const documents = saved()
    open('/settings/billing')
    within(await group('Plan')).getByText('Team · USD 49.00 a month')
    const invoice = within(await group('Invoice INV-2026-000001'))
    invoice.getByText('USD 37.82 to pay by Jan 01, 2036')
    click(invoice.getByRole('button', { name: 'Download invoice INV-2026-000001' }))
    await waitFor(() => expect(documents).toHaveLength(1))
    click(screen.getByRole('link', { name: 'Open billing' }))
    await waitFor(() => expect(where()).toBe('/teams/t1/billing'))
  })

  it('tells a member that their role does not include it', async () => {
    const { sent } = watch()
    open('/settings/billing', 'viewer')
    await screen.findByText(/Your role in this team does not include billing/)
    expect(sent.mock.calls.filter(([r]) => r.path.includes('billing'))).toEqual([])
  })
})

describe('recording money', () => {
  it('records a payment once, showing refusals at the amount', async () => {
    const { bodies } = watch()
    open('/admin/billing/invoices/inv-1')
    click(await screen.findByRole('button', { name: 'Record payment' }))
    await dialog('Record a cash payment')
    expect(field('Amount (USD)').value).toBe('37.82')
    const record = () => click(within(screen.getByRole('dialog', { name: 'Record a cash payment' })).getByRole('button', { name: 'Record payment' }))
    type('Amount (USD)', '10.005')
    record()
    await screen.findByText(/at most 2 decimal places/)
    type('Amount (USD)', '50')
    record()
    await screen.findByText('That is more than is left to pay.')
    type('Amount (USD)', '10.50')
    type('Reference number', 'R-200')
    record()
    await screen.findByText('Recorded USD 10.50.')
    await waitFor(() => expect(sum('To pay')).toContain('USD 27.32'))
    const sentBodies = bodies('POST', '/admin/billing/invoices/inv-1/payments')
    expect(sentBodies.map((b) => b.amountMinor)).toEqual([5000, 1050])
    expect(sentBodies[1]).toMatchObject({ currency: 'USD', status: 'paid', reference: 'R-200' })
    // One form, one key, however often it was sent.
    expect(sentBodies[1].idempotencyKey).toBe(sentBodies[0].idempotencyKey)
    // The next form has its own.
    press('Record payment')
    await dialog('Record a cash payment')
    record()
    await waitFor(() => expect(bodies('POST', '/admin/billing/invoices/inv-1/payments')).toHaveLength(3))
    expect(bodies('POST', '/admin/billing/invoices/inv-1/payments')[2].idempotencyKey).not.toBe(sentBodies[0].idempotencyKey)
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Record payment' })).toBeNull())
  })

  it('waits for money promised, then counts it', async () => {
    open('/admin/billing/invoices/inv-1')
    click(await screen.findByRole('button', { name: 'Record payment' }))
    await dialog('Record a cash payment')
    type('Amount (USD)', '5')
    await choose('The money is', 'Promised, not yet received')
    click(within(screen.getByRole('dialog', { name: 'Record a cash payment' })).getByRole('button', { name: 'Record payment' }))
    await waitFor(() => expect(sum('Awaited')).toContain('USD 5.00'))
    expect(sum('To pay')).toContain('USD 37.82')
    await act('the payment of USD 5.00', 'Mark as received')
    await answer('Mark as received')
    await waitFor(() => expect(sum('To pay')).toContain('USD 32.82'))
  })

  it('gives money back, and withdraws a mistake saying why', async () => {
    open('/admin/billing/invoices/inv-1')
    await act('the payment of USD 20.00', 'Record a refund')
    await dialog('Record a refund')
    expect(field('Amount (USD)').value).toBe('20.00')
    type('Amount (USD)', '5')
    press('Record refund')
    await screen.findByText('Recorded USD 5.00 given back.')
    await screen.findByText('USD 5.00 given back')
    // Money was given back from it, so it is not offered for cancelling.
    click(screen.getByRole('button', { name: 'Actions for the payment of USD 20.00' }))
    await screen.findByRole('menuitem', { name: 'Record a refund' })
    expect(screen.queryByRole('menuitem', { name: 'Cancel record' })).toBeNull()
    click(screen.getByRole('menuitem', { name: 'Record a refund' }))
    await dialog('Record a refund')
    press('Cancel')
    await act('the refund of USD 5.00', 'Cancel record')
    await dialog('Cancel this record?')
    const confirm = () => click(within(screen.getByRole('dialog', { name: 'Cancel this record?' })).getByRole('button', { name: 'Cancel record' }))
    confirm()
    await screen.findByText('Say why.')
    type('Reason', 'Typed twice')
    confirm()
    await screen.findByText('Cancelled: Typed twice')
    await waitFor(() => expect(screen.queryByText('USD 5.00 given back')).toBeNull())
  })

  it('lists every payment, with the same actions', async () => {
    open('/admin/billing/payments')
    await act('the payment of INV-2026-000002', 'Record a refund')
    await dialog('Record a refund')
    press('Record refund')
    await screen.findByText('Recorded USD 100.00 given back.')
    await waitFor(async () => expect((await row('R-101')).textContent).toContain('Refunded'))
  })
})

describe('invoices', () => {
  it('are drafted, then issued, then fixed', async () => {
    const { bodies } = watch()
    open('/admin/billing/invoices')
    click(await screen.findByRole('button', { name: 'New invoice' }))
    await heading('New invoice')
    await screen.findByLabelText('Description')
    // The settings give the tax.
    expect(field('Tax rate (%)').value).toBe('18')
    type('Quantity', '2')
    press('Create draft')
    await screen.findByText('Choose a team.')
    screen.getByText('Describe the line.')
    await choose('Team', 'Support (Priya Menon)')
    type('Description', 'Training')
    type('Quantity', '3')
    type('Unit price', '100.10')
    await screen.findByText('Total USD 354.35')
    press('Add line')
    const second = within(screen.getByRole('group', { name: 'Line 2' }))
    expect(second.getByRole('button', { name: 'Remove line 2' })).toBeTruthy()
    click(second.getByRole('button', { name: 'Remove line 2' }))
    press('Create draft')
    await heading('Draft invoice')
    expect(bodies('POST', '/admin/billing/invoices')[0]).toMatchObject({
      teamId: 't2', currency: 'USD', taxRateBps: 1800, items: [{ description: 'Training', quantity: 3, unitAmountMinor: 10010 }],
    })
    // Nothing is paid against a draft.
    expect(screen.queryByRole('button', { name: 'Record payment' })).toBeNull()

    click(screen.getByRole('link', { name: 'Edit' }))
    await heading('Edit draft invoice')
    await waitFor(() => expect(field('Unit price').value).toBe('100.10'))
    type('Quantity', '2')
    press('Save draft')
    await heading('Draft invoice')
    await waitFor(() => expect(sum('Total')).toContain('USD 236.24'))

    press('Issue')
    await answer('Issue')
    await heading('Invoice INV-2026-000003')
    expect(screen.queryByRole('link', { name: 'Edit' })).toBeNull()
    screen.getByRole('button', { name: 'Record payment' })
  })

  it('are cancelled only when nothing is held against them', async () => {
    open('/admin/billing/invoices/inv-1')
    await heading('Invoice INV-2026-000001')
    press('Cancel invoice')
    await answer('Cancel invoice')
    await screen.findAllByText(/Money is held or awaited/)
    await act('the payment of USD 20.00', 'Cancel record')
    await dialog('Cancel this record?')
    type('Reason', 'Wrong invoice')
    click(within(screen.getByRole('dialog', { name: 'Cancel this record?' })).getByRole('button', { name: 'Cancel record' }))
    await screen.findByText('The record is cancelled.')
    press('Cancel invoice')
    await answer('Cancel invoice')
    await screen.findByText('The invoice is cancelled.')
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Cancel invoice' })).toBeNull())
    expect(screen.queryByRole('button', { name: /^Actions for/ })).toBeNull()
  })
})

describe('plans, subscriptions and settings', () => {
  it('adds and changes a plan', async () => {
    const { bodies } = watch()
    open('/admin/billing/plans')
    within(await group('Starter')).getByText('Not on offer')
    press('Add plan')
    await dialog('Add plan')
    const add = () => click(within(screen.getByRole('dialog', { name: 'Add plan' })).getByRole('button', { name: 'Add plan' }))
    type('Name', 'Yen')
    type('Code', 'team')
    type('Price', '1500.50')
    await choose('Currency', 'JPY · Japanese yen')
    add()
    await screen.findByText(/JPY has no smaller unit/)
    type('Price', '1500')
    add()
    await screen.findByText('Another plan has this code.')
    type('Code', 'yen')
    add()
    within(await group('Yen')).getByText('JPY 1,500 a month')
    expect(bodies('POST', '/admin/billing/plans')[1]).toMatchObject({ priceMinor: 1500, currency: 'JPY', features: [], active: true })

    click(screen.getByRole('button', { name: 'Edit Team' }))
    await dialog('Change Team')
    expect(field('Price').value).toBe('49.00')
    expect(field('Code').readOnly).toBe(true)
    type('Price', '59')
    press('Save')
    await waitFor(async () => within(await group('Team')).getByText('USD 59.00 a month'))
  })

  it('changes and ends the plan of a team', async () => {
    open('/admin/billing/subscriptions')
    await act('Design', 'Change plan')
    await dialog('Change the plan of Design')
    await choose('Plan', 'Business · USD 499.00 a year')
    press('Change plan')
    await screen.findByText('The Business plan has started.')
    await waitFor(async () => expect((await row('Business')).textContent).toContain('Running'))
    click((await screen.findAllByRole('button', { name: 'Actions for Design' }))[0])
    click(await screen.findByRole('menuitem', { name: 'End plan' }))
    await answer('End plan')
    await screen.findByText('The plan of Design has ended.')
    await waitFor(() => expect(screen.queryByText('Running')).toBeNull())
  })

  it('saves the settings invoices start from', async () => {
    const { bodies } = watch()
    open('/admin/billing/settings')
    await screen.findByLabelText('Tax rate (%)')
    type('Tax rate (%)', '7.5')
    type('Days to pay', '400')
    press('Save')
    await screen.findByText('Choose from 0 to 365 days.')
    type('Days to pay', '30')
    press('Save')
    await screen.findByText('The billing settings are saved.')
    expect(bodies('PUT', '/admin/billing/settings')[0]).toMatchObject({ dueDays: 30, tax: { label: 'Tax', rateBps: 750 } })
  })
})

describe('who may', () => {
  it('lets someone who may only look, look', async () => {
    open('/admin/billing/invoices/inv-1', 'manager')
    await heading('Invoice INV-2026-000001')
    screen.getByText('Paid at the front desk')
    for (const name of ['Record payment', 'Cancel invoice', 'Issue']) expect(screen.queryByRole('button', { name }), name).toBeNull()
    expect(screen.queryByRole('button', { name: /^Actions for/ })).toBeNull()
    screen.getByRole('button', { name: 'Download PDF' })
  })

  it('keeps those without the permission out, and the menu quiet about it', async () => {
    open('/admin/billing', 'viewer')
    await screen.findByText('You cannot open this page')
    expect(within(screen.getByRole('navigation', { name: 'Main' })).queryByRole('button', { name: 'Billing' })).toBeNull()
  })

  it('shows what is owed across teams, each currency apart', async () => {
    open('/admin/billing')
    within(await group('To pay')).getByText('USD 37.82')
    within(await group('Received, last 30 days')).getByText('USD 120.00')
    within(await screen.findByRole('table', { name: 'Latest invoices' })).getByText('INV-2026-000002')
    // The group of a page one is on starts open.
    click(within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', { name: 'Plans' }))
    await heading('Plans')
  })
})
