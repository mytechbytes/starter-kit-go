// The money taken, on the platform's dashboard.
import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { open, press } from '@/test/render'

const panel = (name: string) => within(screen.getByRole('region', { name }))
const figure = (name: string) => within(screen.getByRole('group', { name }))

describe('money on the dashboard', () => {
  it('is a headline figure', async () => {
    open('/')
    await screen.findByRole('group', { name: 'Total payments' })
    figure('Total payments').getByText('USD 120.00')
  })

  it('says each share of the payments beside the ring', async () => {
    open('/')
    await screen.findByRole('region', { name: 'Payments' })
    const shares = within(panel('Payments').getByRole('list', { name: 'Shares' })).getAllByRole('listitem')
    expect(shares.map((s) => s.textContent)).toEqual(['Received96%', 'Awaited4%', 'Given back0%'])
    panel('Payments').getByText('USD 120.00')
    press('Show Payments as a table')
    expect(panel('Payments').getByRole('table').textContent).toContain('USD 5.00')
  })

  it('is shown to those who may see payments', async () => {
    open('/', 'manager')
    await screen.findByRole('region', { name: 'Payments' })
  })

  it('shows a viewer none', async () => {
    open('/', 'viewer')
    await screen.findByRole('region', { name: 'System health' })
    expect(screen.queryByRole('region', { name: 'Payments' })).toBeNull()
    expect(screen.queryByRole('group', { name: 'Total payments' })).toBeNull()
  })
})
