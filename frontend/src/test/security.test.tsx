// The security settings: how an account is signed in to, where it is signed in, and leaving.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { authApi } from '@/api'
import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { leaving } from '@/features/security/connection-rows'

import { actingAs, fakeServer, joining } from './fake-api/server'
import { answer, choose, click, open, press, type, where } from './render'

const PASSWORD = 'Demo@12345'
const group = (name: string) => within(screen.getByRole('group', { name }))
const dialog = async (name: string | RegExp) => within(await screen.findByRole('dialog', { name }))
/** Presses a button inside the open dialog of this name. */
const confirmIn = async (name: string | RegExp, button: string) => click((await dialog(name)).getByRole('button', { name: button }))
const closed = (name: string | RegExp) => waitFor(() => expect(screen.queryByRole('dialog', { name })).toBeNull())
function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  const bodies = (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body)
  return { sent, bodies }
}
async function security(as: 'viewer' | 'admin' = 'viewer') {
  open('/settings/security', as)
  await screen.findByRole('group', { name: 'Email address' })
}

describe('the email address', () => {
  it('changes only after the password, and waits for the link', async () => {
    await security()
    press('Change email address')
    await dialog('Change your email')
    type('New email', 'leo@example.com')
    press('Send the link')
    await screen.findByText('Enter your current password.')
    type('Current password', 'wrong')
    press('Send the link')
    await screen.findByText('This is not your current password.')
    type('Current password', PASSWORD)
    press('Send the link')
    await screen.findByText('Check leo@example.com for the link.')
    await waitFor(() => group('Email waiting to be confirmed').getByText('leo@example.com'))
    // The address in use is unchanged until then.
    group('Email address').getByText('viewer@example.com')

    press('Send the link again')
    await screen.findByText('A new link is on its way.')
    press('Cancel change')
    await waitFor(() => expect(screen.queryByRole('group', { name: 'Email waiting to be confirmed' })).toBeNull())
  })
})

describe('the mobile number', () => {
  it('is added with a code sent to it, then removed', async () => {
    const { bodies } = watch()
    await security()
    click(await screen.findByRole('button', { name: 'Add mobile number' }))
    await dialog('Add your mobile number')
    type('Mobile number', '98765 43210')
    type('Current password', PASSWORD)
    press('Send a code')
    await screen.findByText('We sent a code to +919876543210.')
    type('Code', '000000')
    press('Confirm number')
    await screen.findByText('That code is wrong.')
    type('Code', '123456')
    press('Confirm number')
    await screen.findByText('Your mobile number is saved.')
    await waitFor(() => group('Mobile number').getByText('+919876543210'))
    expect(bodies('POST', '/profile/phone/code')).toEqual([{ country: 'IN', phone: '98765 43210', currentPassword: PASSWORD }])

    await closed('Enter the code')
    press('Remove mobile number')
    await dialog('Remove your mobile number?')
    type('Current password', PASSWORD)
    await confirmIn('Remove your mobile number?', 'Remove')
    await screen.findByText('Your mobile number is removed.')
  })
})

describe('the password', () => {
  it('is changed with the current one', async () => {
    await security()
    press('Change password')
    await dialog('Change password')
    type('Current password', PASSWORD)
    type('New password', 'a new password')
    screen.getByText(/Password strength/)
    type('New password again', 'another one entirely')
    await confirmIn('Change password', 'Change password')
    await screen.findByText('The two passwords are not the same.')
    type('New password again', 'a new password')
    await confirmIn('Change password', 'Change password')
    await screen.findByText('Your password is changed.')
    await expect(authApi.signIn({ email: 'viewer@example.com', password: 'a new password' })).resolves.toMatchObject({ status: 'signed_in' })
  })

  it('can be set by an account without one that signed in a moment ago', async () => {
    joining.security.u3 = { hasPassword: false }
    const { bodies } = watch()
    await security()
    press('Set a password')
    const form = await dialog('Set a password')
    expect(form.queryByLabelText('Current password')).toBeNull()
    type('New password', 'a first password')
    type('New password again', 'a first password')
    await confirmIn('Set a password', 'Set a password')
    await screen.findByText('Your password is set.')
    expect(bodies('POST', '/profile/password')).toEqual([{ currentPassword: '', newPassword: 'a first password' }])
  })

  it('asks such an account to sign in again if that was long ago', async () => {
    joining.security.u3 = { hasPassword: false }
    joining.recent = false
    await security()
    press('Set a password')
    await dialog('Set a password')
    screen.getByText(/To confirm it is you, sign in again/)
    press('Sign in again')
    await screen.findByText('Sign in again to continue.')
    await waitFor(() => expect(where()).toBe('/sign-in?next=%2Fsettings%2Fsecurity'))
    expect(actingAs()).toBeUndefined()
  })
})

describe('two-step verification', () => {
  it('is set up with an app, gives recovery codes once, and can be turned off', async () => {
    await security()
    press('Turn on 2-step verification')
    await dialog('Turn on 2-step verification')
    type('Current password', PASSWORD)
    press('Continue')
    await dialog('Set up your authenticator app')
    expect(screen.getByRole('img', { name: 'QR code for your authenticator app' }).getAttribute('src')).toMatch(/^data:image\/png/)
    screen.getByText('GEZDGNBVGY3TQOJQ')
    type('Code from the app', '000000')
    press('Turn on')
    await screen.findByText('That code is wrong.')
    type('Code from the app', '123456')
    press('Turn on')
    const codes = await screen.findByRole('list', { name: 'Recovery codes' })
    expect(within(codes).getAllByRole('listitem').map((i) => i.textContent)).toEqual(['abcde-fghjk', 'mnpqr-stuvw'])
    press('I have saved them')
    await waitFor(() => group('2-step verification').getByText('On'))
    group('2-step verification').getByText(/2 recovery codes left/)

    press('Turn off')
    await dialog('Turn off 2-step verification?')
    type('Current password', PASSWORD)
    type('Code from the app, or a recovery code', '123456')
    await confirmIn('Turn off 2-step verification?', 'Turn off')
    await screen.findByText('2-step verification is off.')
    await waitFor(() => group('2-step verification').getByText('Off'))
  })

  it('makes new recovery codes, which can be saved as a file', async () => {
    joining.security.u3 = { twoStep: true }
    const saved: string[] = []
    URL.createObjectURL = vi.fn(() => 'blob:codes')
    URL.revokeObjectURL = vi.fn()
    const clicked = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      saved.push(this.download)
    })
    await security()
    press('New recovery codes')
    await dialog('Make new recovery codes')
    type('Current password', PASSWORD)
    type('Code from the app', '123456')
    press('Make new codes')
    const codes = await screen.findByRole('list', { name: 'Recovery codes' })
    expect(within(codes).getAllByRole('listitem').map((i) => i.textContent)).toEqual(['new11-codes', 'new22-codes'])
    press('Download')
    expect(saved).toEqual(['recovery-codes.txt'])
    press('I have saved them')
    await waitFor(() => expect(screen.queryByRole('list', { name: 'Recovery codes' })).toBeNull())
    clicked.mockRestore()
  })

  it('is asked for after the password at sign-in', async () => {
    joining.security.u1 = { twoStep: true }
    open('/sign-in?next=%2Fusers', null)
    await screen.findByLabelText('Email')
    type('Email', 'admin@example.com')
    type('Password', PASSWORD)
    press('Sign in')
    await screen.findByRole('heading', { name: 'Two-step verification' })
    expect(actingAs()).toBeUndefined()
    await screen.findByLabelText('Code')
    type('Code', '000000')
    press('Verify')
    await screen.findByText('That code is wrong.')
    type('Code', '123456')
    press('Verify')
    await screen.findByRole('heading', { name: 'Users' })
    expect(where()).toBe('/users')
  })

  it('says when the sign-in waiting for it has expired', async () => {
    open('/two-factor', null)
    await screen.findByText('This sign-in has expired. Start again from the sign-in page.')
    screen.getByRole('link', { name: 'Start again' })
  })
})

describe('connected accounts', () => {
  it('connects by going to the provider, and disconnects', async () => {
    joining.security.u3 = { connections: [{ provider: 'google', email: 'leo@gmail.example', connectedAt: '2026-11-01T00:00:00Z', lastUsedAt: null }] }
    const gone = vi.spyOn(leaving, 'to').mockImplementation(() => {})
    const { bodies } = watch()
    await security()
    group('Google').getByText('leo@gmail.example')
    press('Connect Microsoft')
    await dialog('Connect Microsoft')
    type('Current password', PASSWORD)
    press('Continue')
    await waitFor(() => expect(gone).toHaveBeenCalledWith('https://provider.test/microsoft'))
    expect(bodies('POST', '/auth/oauth/microsoft/link')).toEqual([{ currentPassword: PASSWORD, next: '/settings/security' }])

    await closed('Connect Microsoft')
    press('Disconnect Google')
    await dialog('Disconnect Google?')
    type('Current password', PASSWORD)
    await confirmIn('Disconnect Google?', 'Disconnect')
    await screen.findByText('Google is disconnected.')
    await screen.findByRole('button', { name: 'Connect Google' })
    gone.mockRestore()
  })

  it('says once that a provider was connected, on coming back', async () => {
    open('/settings/security?linked=google', 'viewer')
    await screen.findByText('Google is connected.')
    await waitFor(() => expect(where()).toBe('/settings/security'))
  })
})

describe('where you are signed in', () => {
  it('lists each device and signs one out', async () => {
    await security()
    const list = within(await screen.findByRole('region', { name: 'Where you are signed in' }))
    await list.findByRole('group', { name: 'Chrome on macOS' })
    within(list.getByRole('group', { name: 'Chrome on macOS' })).getByText('This device')
    expect(list.queryByRole('button', { name: 'Sign out Chrome on macOS' })).toBeNull()
    list.getByText(/with mobile code from 203.0.113.9/)
    press('Sign out Safari on iOS')
    await answer('Sign out')
    await screen.findByText('Signed out Safari on iOS.')
    await waitFor(() => expect(list.queryByRole('group', { name: 'Safari on iOS' })).toBeNull())
  })

  it('signs out of every device', async () => {
    const { sent } = watch()
    await security()
    click(await screen.findByRole('button', { name: 'Sign out of every device' }))
    await answer('Sign out')
    await screen.findByText('You are signed out on every device.')
    await waitFor(() => expect(where()).toBe('/sign-in'))
    expect(sent.mock.calls.some(([r]) => r.path === '/auth/logout-all')).toBe(true)
    expect(actingAs()).toBeUndefined()
  })
})

describe('history', () => {
  it('lists sign-in attempts, failed ones apart, a page at a time', async () => {
    await security()
    click(await screen.findByRole('link', { name: 'View history' }))
    await screen.findByRole('heading', { name: 'Sign-in history' })
    await screen.findByText('1–10 of 14 results')
    expect(screen.getAllByText('Wrong email or password').length).toBeGreaterThan(0)
    press('Filters')
    await screen.findByRole('dialog')
    await choose('Result', 'Failed')
    await screen.findByText('1–2 of 2 results')
    expect(where()).toContain('status=failed')
  })

  it('lists what changed in the account', async () => {
    open('/settings/security/activity', 'viewer')
    await screen.findByText('changed their password')
    screen.getByText('Chrome on macOS')
    click(screen.getByRole('link', { name: 'Sign-in history' }))
    await screen.findByRole('heading', { name: 'Sign-in history' })
  })
})

describe('leaving', () => {
  it('deactivates the account and signs out', async () => {
    await security()
    press('Deactivate')
    await dialog('Deactivate your account?')
    type('Current password', PASSWORD)
    await confirmIn('Deactivate your account?', 'Deactivate')
    await screen.findByText('Your account is deactivated.')
    expect(where()).toBe('/sign-in')
    await expect(authApi.signIn({ email: 'viewer@example.com', password: PASSWORD })).rejects.toMatchObject({ status: 403 })
  })

  it('deletes the account only with the password', async () => {
    await security()
    click(await screen.findByRole('link', { name: 'Go to delete account' }))
    click(await screen.findByRole('button', { name: 'Delete my account' }))
    await dialog('Delete your account for good?')
    press('Delete account')
    await screen.findByText('Enter your current password.')
    type('Current password', PASSWORD)
    press('Delete account')
    await screen.findByText('Your account is deleted.')
    await expect(authApi.signIn({ email: 'viewer@example.com', password: PASSWORD })).rejects.toMatchObject({ status: 401 })
  })

  it('refuses the only administrator, saying why', async () => {
    await security('admin')
    press('Deactivate')
    await dialog('Deactivate your account?')
    type('Current password', PASSWORD)
    await confirmIn('Deactivate your account?', 'Deactivate')
    await screen.findByText(/You are the only administrator/)
    expect(actingAs()).toBe('u1')
  })
})
