// The menu, the search, notifications and the account.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { app } from '@/app.config'
import { click, open, press, type, where } from './render'

const menu = () => within(screen.getByRole('navigation', { name: 'Main' }))

describe('the shell', () => {
  it('builds the menu from the configuration and marks the current page', async () => {
    open('/assets')
    await screen.findByRole('heading', { name: 'Assets' })
    screen.getByText(app.name)
    expect(menu().getByRole('link', { name: 'Assets' }).hasAttribute('data-active')).toBe(true)
    expect(menu().getByRole('link', { name: 'Dashboard' }).hasAttribute('data-active')).toBe(false)
    screen.getByText('This page is yours to build')
  })

  it('opens a group of pages, which starts open on one of its own', async () => {
    open('/assets')
    await screen.findByRole('heading', { name: 'Assets' })
    const group = menu().getByRole('button', { name: 'Administration' })
    expect(group.getAttribute('aria-expanded')).toBe('false')
    expect(menu().queryByRole('link', { name: 'Theme' })).toBeNull()
    click(group)
    click(menu().getByRole('link', { name: 'Theme' }))
    await screen.findByRole('heading', { name: 'Theme' })
    expect(menu().getByRole('button', { name: 'Administration' }).getAttribute('aria-expanded')).toBe('true')
  })

  it('says when there is no such page', async () => {
    open('/nowhere')
    await screen.findByRole('heading', { name: 'Page not found' })
  })

  it('remembers a narrowed menu', async () => {
    open('/assets')
    await screen.findByRole('heading', { name: 'Assets' })
    press('Toggle Sidebar')
    await waitFor(() => expect(localStorage.getItem('dashboard.preferences')).toContain('"shell.sidebar":false'))
  })

  it('finds a page from the keyboard', async () => {
    open('/assets')
    await screen.findByRole('heading', { name: 'Assets' })
    fireEvent.keyDown(window, { key: 'k', metaKey: true })
    await screen.findByRole('dialog')
    type('Find a page', 'o')
    const names = () => screen.getAllByRole('option').map((o) => o.textContent)
    expect(names()).toContain('Orders')
    type('Find a page', 'user')
    expect(names()).toEqual(['Users', 'Add user'])
    fireEvent.keyDown(screen.getByRole('combobox', { name: 'Find a page' }), { key: 'ArrowDown' })
    fireEvent.keyDown(screen.getByRole('combobox', { name: 'Find a page' }), { key: 'Enter' })
    await screen.findByRole('heading', { name: 'Add user' })
    expect(where()).toBe('/users/new')
  })

  it('says when nothing is found', async () => {
    open('/assets')
    await screen.findByRole('heading', { name: 'Assets' })
    press('Search')
    await screen.findByRole('dialog')
    type('Find a page', 'zzz')
    screen.getByText('Nothing found.')
  })

  it('counts unread notifications until they are read', async () => {
    open('/assets')
    click(await screen.findByRole('button', { name: 'Notifications, 3 unread' }))
    click(await screen.findByRole('menuitem', { name: /Your export is ready/ }))
    await waitFor(() => screen.getByRole('button', { name: 'Notifications, 2 unread', hidden: true }))
    click(screen.getByRole('menuitem', { name: 'Mark all as read' }))
    await waitFor(() => screen.getByRole('button', { name: 'Notifications, 0 unread', hidden: true }))
  })

  it('offers the account menu', async () => {
    open('/assets')
    click(await screen.findByRole('button', { name: 'Account of Sam Taylor' }))
    click(await screen.findByRole('menuitem', { name: 'Profile' }))
    await screen.findByRole('heading', { name: 'Profile' })
  })
})
