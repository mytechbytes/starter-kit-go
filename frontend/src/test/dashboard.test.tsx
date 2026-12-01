import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { choose, open, press, where } from './render'

const panel = (name: string) => within(screen.getByRole('region', { name }))
const figure = (name: string) => within(screen.getByRole('group', { name }))

describe('the dashboard', () => {
  it('shows the headline figures, with their direction in words where there is one', async () => {
    open('/')
    await screen.findByRole('group', { name: 'Total users' })
    const users = figure('Total users')
    users.getByText('42')
    expect(users.getByText('Up', { exact: false }).closest('span')?.parentElement?.textContent).toContain('12.5%')
    users.getByRole('img', { name: 'Trend of total users' })
    expect(figure('Teams').getByText('Down', { exact: false })).toBeTruthy()
    figure('Pending invitations').getByText('3')
    expect(figure('Active users').queryByRole('img')).toBeNull()
  })

  it('has every panel', async () => {
    open('/')
    await screen.findByRole('region', { name: 'New registrations' })
    panel('Sign-ins').getByText('90')
    panel('Sign-ins').getByText('Check health')
    panel('Recent activity').getByText('Priya Menon suspended an account')
    panel('Largest teams').getByText('Design')
    panel('Largest teams').getByText('3 members')
    expect(panel('Recent registrations').getAllByRole('listitem')).toHaveLength(5)
    panel('System health').getByText('Background worker')
    panel('System health').getByText('Not working')
    panel('System health').getByText(/No worker has been heard from/)
  })

  it('gives each chart as a table too', async () => {
    open('/')
    await screen.findByRole('region', { name: 'New registrations' })
    expect(panel('New registrations').queryByRole('table')).toBeNull()
    press('Show New registrations as a table')
    const rows = panel('New registrations').getAllByRole('row')
    expect(rows).toHaveLength(31)
    expect(rows[30].textContent).toContain('5')
    press('Show New registrations as a table')
    expect(panel('New registrations').queryByRole('table')).toBeNull()
  })

  it('changes the period, and keeps it in the address', async () => {
    open('/')
    await screen.findByText('90')
    await choose('Period', 'Last 7 days')
    await screen.findByText('21')
    expect(where()).toBe('/?range=7d')
    press('Show Sign-ins as a table')
    expect(panel('Sign-ins').getAllByRole('row')).toHaveLength(8)
  })

  it('ignores a period it does not know', async () => {
    open('/?range=forever')
    await screen.findByText('90')
  })

  it('leaves out what someone may not see', async () => {
    open('/', 'manager')
    await screen.findByRole('region', { name: 'System health' })
    expect(screen.queryByRole('region', { name: 'Recent activity' })).toBeNull()
    expect(screen.queryByRole('region', { name: 'Largest teams' })).toBeNull()
  })

  it('shows a viewer no figures of others', async () => {
    open('/', 'viewer')
    await screen.findByRole('region', { name: 'System health' })
    screen.getByRole('region', { name: 'Recent registrations' })
  })
})
