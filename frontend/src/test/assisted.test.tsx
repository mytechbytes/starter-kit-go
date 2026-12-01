// An administrator helping someone who cannot sign in, and that person following the link.
import { cleanup, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { usersApi } from '@/api'

import { actAs, joining, mailedLink } from './fake-api/server'
import { click, open, press, type, where } from './render'

const password = 'Demo@12345'
const dialog = () => screen.findByRole('dialog')
const inDialog = async (button: string) => click(within(await dialog()).getByRole('button', { name: button }))
const registration = '/users/u3?tab=registration'

describe('help signing in', () => {
  it('turns two-step verification off after the administrator shows who they are', async () => {
    joining.security.u3 = { twoStep: true }
    open(registration)
    click(await screen.findByRole('button', { name: 'Turn off' }))
    await dialog()
    await inDialog('Turn off')
    await screen.findByText('Enter your current password.')
    type('Current password', 'not it')
    await inDialog('Turn off')
    await screen.findByText('This is not your current password.')
    type('Current password', password)
    await inDialog('Turn off')
    await screen.findByText(/^Two-step verification is off for /)
    // Nothing is left to turn off.
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Turn off' })).toBeNull())
    expect((await usersApi.get('u3')).twoStep).toBe(false)
  })

  it('moves an account to a new address once its person follows the link', async () => {
    open(registration)
    click(await screen.findByRole('button', { name: 'Move account' }))
    await dialog()
    type('New email address', 'admin@example.com')
    type('Current password', password)
    await inDialog('Send the link')
    await screen.findByText('Another account uses this address.')
    type('New email address', 'leo.new@example.org')
    await inDialog('Send the link')
    await screen.findByText('A link was sent to leo.new@example.org.')
    expect((await usersApi.get('u3')).user.email).toBe('viewer@example.com')
    cleanup()

    open(mailedLink('leo.new@example.org', 'recover')!, null)
    await screen.findByRole('heading', { name: 'Get back into your account' })
    await screen.findByText('For leo.new@example.org')
    type('New password', 'a new passphrase')
    type('New password again', 'a new passphrase')
    press('Choose password and sign in')
    await screen.findByText('You are back in your account.')
    await waitFor(() => expect(where()).toBe('/'))
    actAs('u1')
    expect((await usersApi.get('u3')).user.email).toBe('leo.new@example.org')
  })

  it('is not offered to those who may not give it', async () => {
    joining.security.u3 = { twoStep: true }
    open(registration, 'manager')
    await screen.findByText('Two-step verification:')
    expect(screen.queryByRole('region', { name: 'Help signing in' })).toBeNull()
  })

  it('is not offered for one’s own account', async () => {
    joining.security.u1 = { twoStep: true }
    open('/users/u1?tab=registration')
    await screen.findByText('Two-step verification:')
    expect(screen.queryByRole('region', { name: 'Help signing in' })).toBeNull()
  })
})
