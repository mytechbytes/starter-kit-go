// Signing in and out, registering, and what each role is shown.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import { safeNext } from '@/auth/session'

import { actAs, actingAs, fakeServer } from './fake-api/server'
import { click, open, press, type, where } from './render'

const heading = (name: string) => screen.findByRole('heading', { name })
const signIn = async (email: string, password = 'Demo@12345') => {
  await screen.findByLabelText('Email') // the form follows the server's settings
  type('Email', email)
  type('Password', password)
  press('Sign in')
}
const menu = () => within(screen.getByRole('navigation', { name: 'Main' }))

describe('signing in', () => {
  it('sends a visitor to sign in, then to the page asked for', async () => {
    open('/users?status=invited', null)
    await heading('Sign in')
    expect(where()).toBe('/sign-in?next=%2Fusers%3Fstatus%3Dinvited')
    await signIn('admin@example.com')
    await heading('Users')
    expect(where()).toBe('/users?status=invited')
  })

  it('checks the inputs, then says when they are wrong', async () => {
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    press('Sign in')
    await screen.findByText('Enter your password.')
    await signIn('admin@example.com', 'wrong password')
    await screen.findByText('Email or password is wrong.')
    expect(where()).toBe('/sign-in')
  })

  it('shows and hides the password', async () => {
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    const input = () => screen.getByLabelText('Password', { selector: 'input' }) as HTMLInputElement
    expect(input().type).toBe('password')
    press('Show password')
    expect(input().type).toBe('text')
  })

  it('never leaves the application afterwards', async () => {
    for (const bad of ['https://evil.example', '//evil.example', '/\\evil.example', 'users', null]) expect(safeNext(bad)).toBe('/')
    // As they arrive from "?next=%2F%09%2Fevil.example": a browser would read each as another site.
    for (const bad of ['/\t/evil.example', '/\n/evil.example', '/\r/evil.example', '/\t\\evil.example', '/users/\u0000', '/a\\b']) expect(safeNext(bad)).toBe('/')
    expect(safeNext('/teams?tab=members#top')).toBe('/teams?tab=members#top')
    open('/sign-in?next=//evil.example', null)
    await heading('Sign in')
    await signIn('admin@example.com')
    await heading('Dashboard')
    expect(where()).toBe('/')
  })

  it('skips sign-in for someone signed in', async () => {
    open('/sign-in')
    await heading('Dashboard')
  })

  it('signs out', async () => {
    open('/profile')
    await heading('Profile')
    click(screen.getByRole('button', { name: /^Account of Sam Taylor,/ }))
    click(await screen.findByRole('menuitem', { name: 'Sign out' }))
    await heading('Sign in')
    expect(where()).toBe('/sign-in') // not to be brought back after signing in
    expect(actingAs()).toBeUndefined()
  })

  it('goes back to sign-in when the session ends, asking only once', async () => {
    const calls = vi.fn(fakeServer)
    setTransport(calls)
    open('/profile')
    await heading('Profile')
    actAs(undefined)
    click(screen.getByRole('link', { name: 'Add user' }))
    await heading('Sign in')
    await new Promise((resolve) => setTimeout(resolve, 100))
    expect(calls.mock.calls.filter(([r]) => r.path === '/auth/me').length).toBeLessThanOrEqual(2)
  })

  it('offers to try again when the server is not there', async () => {
    setTransport(() => Promise.reject(new TypeError('offline')))
    open('/')
    await screen.findByText('Cannot reach the server.')
    setTransport(fakeServer)
    press('Try again')
    await heading('Dashboard')
  })
})

describe('what each role is shown', () => {
  it('gives an administrator everything', async () => {
    open('/users')
    await heading('Users')
    for (const name of ['Users', 'Roles', 'Permissions', 'Settings']) menu().getByRole('link', { name })
    screen.getByRole('button', { name: 'Add user' })
    screen.getByRole('button', { name: 'Add user' })
  })

  it('lets a viewer look, and no more', async () => {
    open('/users', 'viewer')
    await screen.findByRole('link', { name: 'Asha Novak' })
    menu().getByRole('link', { name: 'Users' })
    for (const name of ['Roles', 'Permissions']) expect(menu().queryByRole('link', { name })).toBeNull()
    menu().getByRole('link', { name: 'Settings' }) // one's own account
    expect(screen.queryByRole('button', { name: 'Add user' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'Add user' })).toBeNull()
    press('Actions for Asha Novak')
    expect((await screen.findAllByRole('menuitem')).map((m) => m.textContent)).toEqual(['View'])
  })

  it('refuses a page by its address too', async () => {
    for (const path of ['/roles', '/roles/permissions', '/settings/workspace', '/users/new']) {
      const view = open(path, 'viewer')
      await screen.findByText('You cannot open this page')
      view.unmount()
    }
  })

  it('shows a user read-only to someone who cannot edit', async () => {
    open('/users/u4', 'viewer')
    await heading('Asha Okafor')
    screen.getByText('You can look at this user, not change them.')
    expect(screen.queryByRole('textbox')).toBeNull()
    expect(screen.queryByRole('button', { name: 'Delete' })).toBeNull()
  })

  it('lets a manager edit but not delete', async () => {
    open('/users', 'manager')
    await screen.findByRole('link', { name: 'Asha Novak' })
    screen.getByRole('button', { name: 'Add user' })
    press('Actions for Asha Novak')
    await screen.findByRole('menuitem', { name: 'Edit' })
    expect(screen.queryByRole('menuitem', { name: 'Delete' })).toBeNull()
  })

  it('offers a manager no role above their own', async () => {
    open('/users/new', 'manager')
    await heading('Add user')
    click(screen.getByRole('combobox', { name: 'Role' }))
    await waitFor(() =>
      expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['The usual role for new accounts', 'Manager', 'User', 'Viewer']))
  })
})
