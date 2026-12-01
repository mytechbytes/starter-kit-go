// Coupons, credit, billing details, automatic payment, GST and flags for some teams, on their screens.
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { leaving } from '@/features/security/connection-rows'

import { online } from './fake'
import { fakeServer } from '@/test/fake-api/server'
import { choose, click, open, press, type, where } from '@/test/render'

const heading = (name: string | RegExp) => screen.findByRole('heading', { name })
const group = (name: string) => screen.findByRole('group', { name })
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const closed = (name: string) => waitFor(() => expect(screen.queryByRole('dialog', { name })).toBeNull())

function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  return (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body as Record<string, unknown>)
}

afterEach(() => vi.restoreAllMocks())

describe('coupons', () => {
  it('are added, checked and withdrawn', async () => {
    const sent = watch()
    open('/admin/billing/coupons')
    await screen.findByText('No coupons yet.')
    press('Add coupon')
    await dialog('Add coupon')
    type('Code', 'save10')
    type('How much', '150')
    click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Add coupon' }))
    await screen.findByText('Enter a percentage above 0 and at most 100.')
    type('How much', '12.5')
    type('Most uses', '3')
    click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Add coupon' }))
    await screen.findByText('Saved the coupon SAVE10.')
    const row = within(await group('SAVE10'))
    row.getByText('12.5% off')
    row.getByText(/Every invoice · 0 of 3 used/)
    expect(sent('POST', '/admin/billing/coupons')[0]).toMatchObject({ code: 'save10', percentBps: 1250, amountMinor: 0, currency: '', periods: null, maxUses: 3 })

    click(row.getByRole('button', { name: 'Edit SAVE10' }))
    const edit = await dialog('Change SAVE10')
    click(within(edit).getByRole('checkbox', { name: 'Can be given' }))
    click(within(edit).getByRole('button', { name: 'Save' }))
    await closed('Change SAVE10')
    within(await group('SAVE10')).getByText('Withdrawn')
  })

  it('are given when a team is put on a plan', async () => {
    online.coupons.push({
      id: 'c1', code: 'HALF', description: '', percentBps: 5000, amountMinor: 0, currency: '', periods: 2, maxUses: null, validUntil: null,
      active: true, uses: 0, createdAt: '2026-11-01T00:00:00Z',
    })
    const sent = watch()
    open('/admin/billing/subscriptions')
    await heading('Subscriptions')
    click(await screen.findByRole('button', { name: 'Put a team on a plan' }))
    await dialog('Put a team on a plan')
    await choose('Team', 'Support (Priya Menon)')
    await choose('Plan', 'Team · USD 49.00 a month')
    type('Coupon code', 'nosuch')
    press('Start plan')
    await screen.findByText('There is no such coupon on offer.')
    type('Coupon code', 'half')
    press('Start plan')
    await screen.findByText('The Team plan has started.')
    await screen.findByText('HALF · 50% off')
    expect(sent('POST', '/admin/billing/subscriptions')[1]).toMatchObject({ couponCode: 'half', withoutTrial: false })
  })
})

describe('an invoice with credit and GST', () => {
  it('shows the parts of the tax, what was taken back and what was used, with the notes to download', async () => {
    online.onInvoice['inv-1'] = {
      taxLines: [{ label: 'CGST', rateBps: 900, minor: 441 }, { label: 'SGST', rateBps: 900, minor: 441 }],
      placeOfSupply: '29 Karnataka', taxCode: '998314', taxNote: 'A note on tax.', discountMinor: 100, discountLabel: 'Coupon HALF',
      creditNotes: [{
        id: 'n1', number: 'CN-2026-000001', totalMinor: 500, taxMinor: 76, forgivenMinor: 200, balanceMinor: 300, currency: 'USD',
        reason: 'Team plan not used from 5 November 2026 to 30 November 2026', issuedAt: '2026-11-05T00:00:00Z',
      }],
      appliedCredit: [{ creditNoteNumber: 'CN-2026-000007', amountMinor: 250 }], creditedMinor: 450,
    }
    const documents: string[] = []
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      if (this.hasAttribute('download')) documents.push(this.getAttribute('href')!)
    })
    open('/teams/t1/billing/invoices/inv-1')
    await heading('Invoice INV-2026-000001')
    const lines = within(screen.getByRole('table', { name: 'Lines' }))
    lines.getByText('CGST 9%')
    lines.getByText('SGST 9%')
    lines.getByText('Discount (Coupon HALF)')
    expect(lines.getByText('Credit').closest('tr')!.textContent).toContain('USD 4.50')
    screen.getByText('29 Karnataka')
    screen.getByText('998314')
    screen.getByText('A note on tax.')
    const credit = within(screen.getByRole('region', { name: 'Credit' }))
    credit.getByText('Credit note CN-2026-000001')
    credit.getByText('USD 2.00 no longer owed · USD 3.00 kept as credit')
    credit.getByText('Used from credit note CN-2026-000007')
    click(credit.getByRole('button', { name: 'Download' }))
    await waitFor(() => expect(documents).toEqual(['/api/v1/teams/t1/billing/credit-notes/n1/pdf?language=en']))
  })

  it('is set up in the billing settings', async () => {
    const sent = watch()
    open('/admin/billing/settings')
    await heading('Billing settings')
    await screen.findByRole('combobox', { name: 'How tax is worked out' })
    expect(screen.queryByLabelText('SAC code')).toBeNull()
    await choose('How tax is worked out', 'India’s GST, by where the team is')
    await choose('State you are registered in', '29 · Karnataka')
    type('SAC code', '12')
    press('Save')
    await screen.findByText('Enter a code of 4 to 8 digits, or leave this empty.')
    type('SAC code', '998314')
    press('Save')
    await screen.findByText('The billing settings are saved.')
    expect(sent('PUT', '/admin/billing/settings')[0]).toMatchObject({ tax: { mode: 'gst', sac: '998314' }, seller: { state: '29' } })
  })
})

describe('a team’s billing', () => {
  it('shows credit, and lets its billing details be changed', async () => {
    online.credit = [{ currency: 'USD', amountMinor: 1234 }]
    const sent = watch()
    open('/teams/t1/billing')
    await screen.findByText('Credit to use on later invoices: USD 12.34')
    click(await screen.findByRole('button', { name: 'Edit billing details' }))
    await dialog('Billing details')
    expect(screen.queryByRole('combobox', { name: 'State' })).toBeNull()
    type('Name on invoices', 'Design Pvt Ltd')
    await choose('Country', 'India')
    await choose('State', '27 · Maharashtra')
    type('Tax ID', 'wrong')
    press('Save')
    await screen.findByText('Enter a GSTIN of 15 characters, or leave this empty.')
    type('Tax ID', '27ABCDE1234F1Z5')
    press('Save')
    await screen.findByText('The billing details are saved.')
    await screen.findByText('Design Pvt Ltd')
    screen.getByText('Maharashtra, India')
    expect(sent('PUT', '/teams/t1/billing/details')[1]).toMatchObject({ country: 'IN', state: '27' })
  })

  it('saves a card on the provider’s page, confirms it and stops using it', async () => {
    const left: string[] = []
    vi.spyOn(leaving, 'to').mockImplementation((url) => void left.push(url))
    const sent = watch()
    open('/teams/t1/billing')
    click(await screen.findByRole('button', { name: 'Save a card' }))
    await dialog('Save a card')
    type('Mobile number', 'me')
    press('Continue')
    await screen.findByText('Enter a mobile number of 8 to 15 digits.')
    type('Mobile number', '+91 98000 00042')
    type('Most charged at once (INR)', '5,000')
    press('Continue')
    await waitFor(() => expect(left).toEqual(['https://rzp.test/save/1']))
    expect(sent('POST', '/teams/t1/billing/autopay')[0]).toEqual({ contact: '+91 98000 00042', maxAmountMinor: 500000 })
  })

  it('shows a card in use and removes it', async () => {
    online.autopay = {
      available: true, waiting: null,
      active: { status: 'active', label: 'Visa •••• 1111', maxAmountMinor: 500000, currency: 'INR', url: '', note: '' },
    }
    open('/teams/t1/billing')
    const card = within(await group('Visa •••• 1111'))
    card.getByText('Up to INR 5,000.00 at a time.')
    click(card.getByRole('button', { name: 'Stop' }))
    const sure = await dialog('Stop automatic payment?').catch(() => screen.findByRole('alertdialog', { name: 'Stop automatic payment?' }))
    click(within(sure).getByRole('button', { name: 'Stop' }))
    await screen.findByText('Automatic payment is off.')
    await waitFor(() => expect(screen.queryByRole('group', { name: 'Visa •••• 1111' })).toBeNull())
  })

  it('says nothing of cards where they cannot be saved', async () => {
    online.autopay = { available: false, active: null, waiting: null }
    open('/teams/t1/billing')
    await group('Tax ID')
    expect(screen.queryByRole('region', { name: 'Automatic payment' })).toBeNull()
  })
})

describe('a flag for some teams', () => {
  it('is aimed at teams and a share of them', async () => {
    const sent = watch()
    open('/admin/features')
    await heading('Feature flags')
    press('Add flag')
    await dialog('Add flag')
    type('Key', 'reports.new')
    type('Name', 'New reports')
    press('Add')
    await closed('Add flag')
    click(await screen.findByRole('button', { name: 'Choose who gets New reports' }))
    await dialog('Who gets New reports')
    await choose('On for', 'Some teams')
    type('Share of all teams (%)', '25')
    click(await screen.findByRole('checkbox', { name: 'Design' }))
    press('Save')
    await screen.findByText(/For 1 team, 25% of teams/)
    expect(sent('PATCH', '/admin/features/reports.new')[0]).toEqual({ audience: { targeted: true, teamIds: ['t1'], planIds: [], percent: 25 } })
    expect(where()).toBe('/admin/features')
  })
})
