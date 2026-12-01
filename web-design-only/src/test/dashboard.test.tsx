import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { choose, click, open, press, where } from './render'

const panel = (name: string) => within(screen.getByRole('region', { name }))

describe('the dashboard', () => {
  it('shows the headline figures with their direction in words', async () => {
    open('/')
    const sales = within(await screen.findByRole('group', { name: 'Total sales' }))
    sales.getByText('$482,450')
    expect(sales.getByText('Up', { exact: false }).closest('span')?.parentElement?.textContent).toContain('18.7%')
    sales.getByRole('img', { name: 'Trend of total sales' })
    expect(within(screen.getByRole('group', { name: 'Total assets' })).getByText('18.4M')).toBeTruthy()
  })

  it('has every panel', async () => {
    open('/')
    await screen.findByRole('region', { name: 'Platform performance' })
    panel('Asset ingestion').getByText('245,320')
    panel('Asset ingestion').getByText('Healthy')
    panel('Recent activity').getByText('Payment received')
    panel('Top collections').getByText('Urban Life')
    panel('Top collections').getByText('Down', { exact: false }) // a fall is shown as one
    panel('Top publishers').getByText('$93,240')
    expect(panel('Top publishers').getByRole('link', { name: 'View all: Top publishers' }).getAttribute('href')).toBe('/analytics')
  })

  it('says each share of the whole beside the ring', async () => {
    open('/')
    await screen.findByRole('region', { name: 'Sales by licence type' })
    const shares = within(panel('Sales by licence type').getByRole('list', { name: 'Shares' })).getAllByRole('listitem')
    expect(shares.map((s) => s.textContent)).toEqual(['Editorial42%', 'Commercial34%', 'Enterprise24%'])
    panel('Sales by licence type').getByText('$482.5K')
  })

  it('gives each chart as a table too', async () => {
    open('/')
    await screen.findByRole('region', { name: 'Platform performance' })
    expect(panel('Platform performance').queryByRole('table')).toBeNull()
    press('Show Platform performance as a table')
    const rows = panel('Platform performance').getAllByRole('row')
    expect(rows).toHaveLength(31)
    expect(rows[30].textContent).toContain('324,000')
    press('Show Platform performance as a table')
    expect(panel('Platform performance').queryByRole('table')).toBeNull()
  })

  it('changes the period, and keeps it in the address', async () => {
    open('/')
    await screen.findByText('$482,450')
    await choose('Period', 'Last 7 days')
    await screen.findByText('$112,572')
    expect(where()).toBe('/?range=7d')
    press('Show Asset ingestion as a table')
    expect(panel('Asset ingestion').getAllByRole('row')).toHaveLength(8)
  })

  it('ignores a period it does not know', async () => {
    open('/?range=forever')
    await screen.findByText('$482,450')
  })

  it('leads to other pages', async () => {
    open('/')
    click(await screen.findByRole('link', { name: 'View all: Top collections' }))
    await screen.findByRole('heading', { name: 'Collections' })
    await waitFor(() => expect(where()).toBe('/collections'))
  })
})
