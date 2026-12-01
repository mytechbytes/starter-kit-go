// A forgotten password and an invitation: the pages opened from an email, and the rules behind their links.
import { screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { authApi, invitationApi, passwordApi, usersApi } from '@/api'

import { actAs, actingAs, mailedLink } from './fake-api/server'
import { choose, click, open, press, type, where } from './render'

const heading = (name: string) => screen.findByRole('heading', { name })
const follow = (name: string) => screen.findByRole('link', { name }).then(click)
const tokenOf = (link: string | null) => link!.split('#token=')[1]
/** Opens the link of the newest email, as someone would from their inbox: in a freshly loaded application. */
function openMailed(view: ReturnType<typeof open>, email: string, kind: 'reset' | 'invite', as: Parameters<typeof open>[1]) {
  const link = mailedLink(email, kind)
  expect(link).not.toBeNull()
  view.unmount()
  open(link!, as)
}

async function newPassword(password: string, again = password) {
  await screen.findByLabelText('New password', { selector: 'input' })
  type('New password', password)
  type('New password again', again)
  press('Change password')
}

/** A reset link for the viewer. */
async function resetLink() {
  await passwordApi.forgot('viewer@example.com')
  return mailedLink('viewer@example.com', 'reset')!
}

/** An invitation for someone new, made by the administrator. */
async function invite(email = 'new@example.com') {
  const before = actingAs()
  actAs('u1')
  const made = await usersApi.create({ name: 'New Person', email, roleId: 'manager' })
  actAs(before)
  return { user: made.user, link: mailedLink(email, 'invite')! }
}

afterEach(() => vi.useRealTimers())

describe('a forgotten password', () => {
  it('goes from the sign-in page to a new password', async () => {
    const view = open('/sign-in', null)
    await follow('Forgot password?')
    await heading('Forgot password')
    press('Send the link')
    await screen.findByText('Enter a valid email address.')
    type('Email', 'Viewer@Example.com')
    press('Send the link')
    await heading('Check your email')

    openMailed(view, 'viewer@example.com', 'reset', null)
    await screen.findByText('For viewer@example.com')
    await newPassword('a brand new one', 'not the same one')
    await screen.findByText('The two passwords are not the same.')
    await newPassword('a brand new one')
    await screen.findByText('Your password is changed. Sign in with the new one.')
    expect(where()).toBe('/sign-in')

    await expect(authApi.signIn({ email: 'viewer@example.com', password: 'Demo@12345' })).rejects.toMatchObject({ status: 401 })
    await expect(authApi.signIn({ email: 'viewer@example.com', password: 'a brand new one' })).resolves.toMatchObject({ status: 'signed_in' })
  })

  it('answers the same for an address without an account', async () => {
    open('/forgot-password', null)
    await heading('Forgot password')
    type('Email', 'nobody@example.com')
    press('Send the link')
    await screen.findByText(/has an account, a link to choose a new password is on its way/)
    expect(mailedLink('nobody@example.com', 'reset')).toBeNull()
  })

  it('sends nothing to someone disabled or only invited', async () => {
    const { user } = await invite()
    actAs('u1')
    await usersApi.bulk('deactivate', ['u3'])
    for (const email of ['viewer@example.com', user.email]) {
      await expect(passwordApi.forgot(email!)).resolves.toBeUndefined()
      expect(mailedLink(email!, 'reset')).toBeNull()
    }
  })

  it('has links that work once', async () => {
    const link = await resetLink()
    await passwordApi.reset(tokenOf(link), 'first new password')
    open(link, null)
    await screen.findByText('This link has expired or was already used.')
    await follow('Send a new link')
    await heading('Forgot password')
  })

  it('has links that end after an hour, or when a newer one is sent', async () => {
    const first = tokenOf(await resetLink())
    const second = tokenOf(await resetLink())
    expect(second).not.toBe(first)
    await expect(passwordApi.check(first)).rejects.toMatchObject({ status: 410 })
    await expect(passwordApi.check(second)).resolves.toEqual({ email: 'viewer@example.com' })

    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(Date.now() + 61 * 60_000)
    await expect(passwordApi.check(second)).rejects.toMatchObject({ status: 410 })
  })

  it('keeps the link usable after a password that is refused', async () => {
    const link = tokenOf(await resetLink())
    await expect(passwordApi.reset(link, 'short')).rejects.toMatchObject({ fields: { password: expect.any(String) } })
    await expect(passwordApi.check(link)).resolves.toBeTruthy()
  })

  it('says so when the address has no token, even for someone signed in', async () => {
    open('/reset-password')
    await screen.findByText('This link has expired or was already used.')
  })

  it('signs this browser out once the password is changed', async () => {
    open(await resetLink(), 'viewer')
    await newPassword('changed while in')
    await heading('Sign in')
    expect(actingAs()).toBeUndefined()
  })
})

describe('an invitation', () => {
  it('is sent when a user is added, and creates the account', async () => {
    const view = open('/users/new')
    await heading('Add user')
    type('Name', 'Nia Park')
    type('Email', 'nia@example.com')
    await choose('Role', 'Viewer')
    press('Add user')
    await heading('Nia Park')
    openMailed(view, 'nia@example.com', 'invite', 'admin')

    // The administrator is still signed in here: not to be taken up as them.
    await screen.findByText('admin@example.com')
    expect(screen.queryByLabelText('Name')).toBeNull()
    press('Sign out and continue')

    const name = (await screen.findByLabelText('Name')) as HTMLInputElement
    expect(name.value).toBe('Nia Park')
    screen.getByText('For nia@example.com')
    screen.getByText('Viewer')
    type('Name', 'Nia P.')
    type('Password', 'nia has a password')
    type('Password again', 'nia has a password')
    press('Create my account')
    await screen.findByText('Accept the terms and the privacy policy to continue.')
    click(screen.getByRole('checkbox', { name: /I accept/ }))
    press('Create my account')
    await heading('Dashboard')
    await screen.findByRole('button', { name: /^Account of Nia P\.,/ })
    expect(where()).toBe('/')
    expect((await authApi.me()).user).toMatchObject({ email: 'nia@example.com', status: 'active' })
    await expect(authApi.signIn({ email: 'nia@example.com', password: 'nia has a password' })).resolves.toBeTruthy()
  })

  it('offers the invited role', async () => {
    const { link } = await invite()
    open(link, null)
    await screen.findByText('Manager')
  })

  it('works once', async () => {
    const { link } = await invite()
    await invitationApi.accept({ token: tokenOf(link), name: 'N', password: 'long enough', acceptTerms: true })
    actAs(undefined)
    open(link, null)
    await screen.findByText(/This invitation has expired or was already used/)
  })

  it('is replaced when sent again', async () => {
    const { user, link } = await invite()
    actAs('u1')
    await usersApi.bulk('invite', [user.id])
    await expect(invitationApi.check(tokenOf(link))).rejects.toMatchObject({ status: 410 })
    await expect(invitationApi.check(tokenOf(mailedLink(user.email!, 'invite')))).resolves.toMatchObject({ email: user.email, roleName: 'Manager' })
  })

  it('can be resent from the user’s page, which then shows the new link', async () => {
    open('/users/u8') // invited in data.json, with no email sent yet
    await screen.findByRole('button', { name: 'Resend invitation' })
    const email = (screen.getByLabelText('Email') as HTMLInputElement).value
    expect(mailedLink(email, 'invite')).toBeNull()
    press('Resend invitation')
    await waitFor(() => expect(mailedLink(email, 'invite')).not.toBeNull())
  })

  it('is not sent to someone who has joined', async () => {
    actAs('u1')
    await expect(usersApi.bulk('invite', ['u3'])).rejects.toMatchObject({ status: 409 })
  })

  it('stops working when the user is deleted, and follows a corrected address', async () => {
    const { user, link } = await invite()
    actAs('u1')
    await usersApi.update(user.id, { name: user.name, email: 'right@example.com', roleId: user.roleId!, firstName: '', lastName: '', jobTitle: '', company: '' })
    await expect(invitationApi.check(tokenOf(link))).rejects.toMatchObject({ status: 410 })
    const next = tokenOf(mailedLink('right@example.com', 'invite'))
    await expect(invitationApi.check(next)).resolves.toMatchObject({ email: 'right@example.com' })
    await usersApi.bulk('delete', [user.id])
    await expect(invitationApi.check(next)).rejects.toMatchObject({ status: 410 })
  })

  it('is not one kind of link for another', async () => {
    const reset = tokenOf(await resetLink())
    const { link } = await invite()
    await expect(invitationApi.check(reset)).rejects.toMatchObject({ status: 410 })
    await expect(passwordApi.check(tokenOf(link))).rejects.toMatchObject({ status: 410 })
  })

  it('stays signed in if asked to', async () => {
    const { link } = await invite()
    open(link, 'viewer')
    await follow('Stay signed in')
    await heading('Dashboard')
    await waitFor(() => expect(actingAs()).toBe('u3'))
  })
})
