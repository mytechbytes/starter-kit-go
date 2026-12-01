// The menu, notifications and the account.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { app } from '@/app.config'
import { click, open, press } from './render'

const menu = () => within(screen.getByRole('navigation', { name: 'Main' }))

describe('the shell', () => {
  it('builds the menu from the configuration and marks the current page', async () => {
    open('/settings/export')
    await screen.findByRole('heading', { name: 'Account settings' })
    screen.getByText(app.name)
    expect(menu().getByRole('link', { name: 'Settings' }).hasAttribute('data-active')).toBe(true)
    expect(menu().getByRole('link', { name: 'Dashboard' }).hasAttribute('data-active')).toBe(false)
  })

  it('opens a group of pages, which starts open on one of its own', async () => {
    open('/settings/export')
    await screen.findByRole('heading', { name: 'Account settings' })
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
    open('/theme')
    await screen.findByRole('heading', { name: 'Theme' })
    press('Toggle Sidebar')
    await waitFor(() => expect(localStorage.getItem('dashboard.preferences')).toContain('"shell.sidebar":false'))
  })

  it('counts unread notifications until they are read', async () => {
    open('/theme')
    click(await screen.findByRole('button', { name: 'Notifications, 3 unread' }))
    click(await screen.findByRole('menuitem', { name: /New sign-in to your account/ }))
    // Following one opens where it leads, and marks it read.
    await screen.findByRole('heading', { name: 'Account settings' })
    click(await screen.findByRole('button', { name: 'Notifications, 2 unread' }))
    click(await screen.findByRole('menuitem', { name: 'Mark all as read' }))
    await waitFor(() => screen.getByRole('button', { name: 'Notifications, 0 unread', hidden: true }))
  })

  it('offers the account menu', async () => {
    open('/theme')
    click(await screen.findByRole('button', { name: /^Account of Sam Taylor,/ }))
    click(await screen.findByRole('menuitem', { name: 'Profile' }))
    await screen.findByRole('heading', { name: 'Profile' })
  })
})
