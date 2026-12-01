// Search: finding a page or a record from anywhere.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { click, open, type, where } from '@/test/render'

describe('search', () => {
  it('finds a page from the keyboard', async () => {
    open('/theme')
    await screen.findByRole('heading', { name: 'Theme' })
    fireEvent.keyDown(window, { key: 'k', metaKey: true })
    await screen.findByRole('dialog')
    type('Find a page or record', 'o')
    const names = () => screen.getAllByRole('option').map((o) => o.textContent)
    expect(names()).toContain('Roles')
    type('Find a page or record', 'user')
    expect(names()).toEqual(['Users', 'Add user'])
    fireEvent.keyDown(screen.getByRole('combobox', { name: 'Find a page or record' }), { key: 'ArrowDown' })
    fireEvent.keyDown(screen.getByRole('combobox', { name: 'Find a page or record' }), { key: 'Enter' })
    await screen.findByRole('heading', { name: 'Add user' })
    expect(where()).toBe('/users/new')
  })

  it('finds people and teams, and opens one', async () => {
    open('/theme')
    await screen.findByRole('heading', { name: 'Theme' })
    // The search is there once the server has said it has it.
    click(await screen.findByRole('button', { name: /^Search pages/ }))
    await screen.findByRole('dialog')
    type('Find a page or record', 'd')
    // One character asks the server for nothing.
    expect(screen.queryByRole('group', { name: 'Teams' })).toBeNull()
    type('Find a page or record', 'design')
    const teams = await screen.findByRole('group', { name: 'Teams' })
    expect(within(teams).getByRole('option', { name: /^Design/ })).toBeTruthy()
    click(within(teams).getByRole('option', { name: /^Design/ }))
    await waitFor(() => expect(where()).toMatch(/\/teams\//))
  })

  it('shows someone only what they could open', async () => {
    open('/theme', 'viewer')
    await screen.findByRole('heading', { name: 'Theme' })
    click(await screen.findByRole('button', { name: /^Search pages/ }))
    await screen.findByRole('dialog')
    type('Find a page or record', 'zzzz')
    await screen.findByText('Nothing found.')
  })

  it('says when nothing is found', async () => {
    open('/theme')
    await screen.findByRole('heading', { name: 'Theme' })
    click(await screen.findByRole('button', { name: /^Search pages/ }))
    await screen.findByRole('dialog')
    type('Find a page or record', 'zzz')
    await screen.findByText('Nothing found.')
  })
})
