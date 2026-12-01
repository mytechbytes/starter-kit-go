// Joining and signing in: email, mobile number and providers, and the pages an email or a provider leads to.
import { screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { authApi, settingsApi } from '@/api'
import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { strength } from '@/features/auth/password-strength'

import { actAs, actingAs, addLink, fakeServer, joining, mailedLink } from './fake-api/server'
import { choose, click, open, press, type, where } from './render'

const heading = (name: string) => screen.findByRole('heading', { name })
const tick = (name: RegExp) => click(screen.getByRole('checkbox', { name }))
/** Notes what the screens send. */
function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  const bodies = (path: string) => sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.path === path).map((r) => r.body)
  return { sent, bodies }
}

async function fillIn(email = 'nia@example.com') {
  await screen.findByLabelText('First name')
  type('First name', 'Nia')
  type('Last name', 'Park')
  type('Email', email)
  type('Password', 'long enough')
  type('Password again', 'long enough')
}

describe('signing in with email', () => {
  it('remembers the person if asked', async () => {
    const { bodies } = watch()
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    type('Email', 'admin@example.com')
    type('Password', 'Demo@12345')
    tick(/Remember me/)
    press('Sign in')
    await heading('Dashboard')
    expect(bodies('/auth/login')).toEqual([{ email: 'admin@example.com', password: 'Demo@12345', remember: true }])
  })

  it('offers to send the link again for an address not yet confirmed', async () => {
    await authApi.register({ firstName: 'Nia', lastName: '', email: 'nia@example.com', password: 'long enough', company: '', jobTitle: '', country: '', acceptTerms: true })
    const first = mailedLink('nia@example.com', 'verify')
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    expect(screen.queryByRole('button', { name: 'Send the link again' })).toBeNull()
    type('Email', 'nia@example.com')
    type('Password', 'long enough')
    press('Sign in')
    await screen.findByText(/Confirm your email address first/)
    press('Send the link again')
    await screen.findByText('If that account is waiting, a new link is on its way.')
    expect(mailedLink('nia@example.com', 'verify')).not.toBe(first)
  })

  it('offers each provider that is set up, keeping where the person was going', async () => {
    open('/sign-in?next=%2Fusers', null)
    const google = await screen.findByRole('link', { name: 'Continue with Google' })
    expect(google.getAttribute('href')).toBe('/api/v1/auth/oauth/google/start?next=%2Fusers')
    screen.getByRole('link', { name: 'Continue with Microsoft' })
    expect(screen.queryByRole('link', { name: 'Continue with Apple' })).toBeNull()
  })

  it('shows only what the server offers', async () => {
    joining.mobile = false
    joining.providers = []
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    expect(screen.queryByRole('link', { name: 'Mobile number' })).toBeNull()
    expect(screen.queryByRole('link', { name: /^Continue with/ })).toBeNull()
  })
})

describe('a mobile number', () => {
  const askForCode = async () => {
    click(await screen.findByRole('link', { name: 'Mobile number' }))
    await screen.findByLabelText('Mobile number')
    type('Mobile number', '98765 43210')
    press('Send me a code')
    await screen.findByText('+919876543210')
  }

  it('checks the code, saying what is wrong with it', async () => {
    const { bodies } = watch()
    open('/sign-in', null)
    await askForCode()
    expect(bodies('/auth/otp/request')).toEqual([{ phone: '98765 43210', country: 'IN' }])
    // A new code can be asked for only after a wait.
    expect((screen.getByRole('button', { name: /^Send a new code in \d+s$/ }) as HTMLButtonElement).disabled).toBe(true)
    press('Continue')
    await screen.findByText('Enter the 6 digits.')
    type('Code', '000000')
    press('Continue')
    await screen.findByText('That code is wrong. 4 tries left.')
    type('Code', '123456')
    press('Continue')
    await heading('Almost done')
  })

  it('sends another code after the wait, or lets the number be changed', async () => {
    const { bodies } = watch()
    open('/sign-in', null)
    await askForCode()
    press('Use a different number')
    await screen.findByLabelText('Mobile number')
    type('Mobile number', '98765 43210')
    press('Send me a code')
    await screen.findByRole('button', { name: /^Send a new code in \d+s$/ })
    const later = vi.spyOn(Date, 'now').mockReturnValue(Date.now() + 61_000)
    const again = await screen.findByRole('button', { name: 'Send a new code' }, { timeout: 3000 })
    click(again)
    await screen.findByText('A new code is on its way.')
    later.mockRestore()
    expect(bodies('/auth/otp/request')).toHaveLength(3)
  })

  it('leads a new number through the last details', async () => {
    joining.requiredFields = ['company']
    open('/sign-in', null)
    await askForCode()
    type('Code', '123456')
    press('Continue')
    await screen.findByText('Create your account for +919876543210.')
    type('First name', 'Ravi')
    press('Create account')
    await screen.findByText('Enter your company.')
    screen.getByText('Accept the terms and the privacy policy to continue.')
    type('Company', 'Acme')
    tick(/I accept/)
    press('Create account')
    await heading('Dashboard')
    await screen.findByRole('button', { name: /^Account of Ravi,/ })
  })

  it('goes back to the number', async () => {
    open('/sign-in', null)
    await askForCode()
    press('Use a different number')
    await screen.findByRole('button', { name: 'Send me a code' })
  })

  it('offers countries by name and dialling code', async () => {
    open('/register?method=mobile', null)
    await screen.findByLabelText('Mobile number')
    await choose('Country', 'United States (+1)')
  })
})

describe('registering with email', () => {
  it('asks to check the email, then confirms with the password and signs in', async () => {
    const view = open('/register', null)
    await fillIn()
    type('Password again', 'different one')
    press('Create account')
    await screen.findByText('The two passwords are not the same.')
    screen.getByText('Accept the terms and the privacy policy to continue.')
    type('Password again', 'long enough')
    tick(/I accept/)
    press('Create account')
    await heading('Check your email')
    expect(actingAs()).toBeUndefined()

    view.unmount()
    open(mailedLink('nia@example.com', 'verify')!, null)
    await screen.findByText('For nia@example.com')
    type('Password', 'not that one')
    press('Confirm and sign in')
    await screen.findByText('That is not the password chosen for this account.')
    type('Password', 'long enough')
    press('Confirm and sign in')
    await heading('Dashboard')
    expect((await authApi.me()).user).toMatchObject({ name: 'Nia Park', status: 'active' })
  })

  it('says the same for an address that has an account', async () => {
    open('/register', null)
    await fillIn('admin@example.com')
    tick(/I accept/)
    press('Create account')
    await heading('Check your email')
    expect(screen.queryByText(/already in use/)).toBeNull()
  })

  it('shows how strong the password is', async () => {
    open('/register', null)
    await screen.findByLabelText('First name')
    expect(screen.queryByText(/Password strength/)).toBeNull()
    type('Password', 'abc')
    await screen.findByText('Password strength: Too short')
    type('Password', 'Tr4velling-light-today')
    await screen.findByText('Password strength: Strong')
    expect(['short', 'password123', 'aaaaaaaaaa', 'orchidriver', 'orchidriver-9X'].map(strength)).toEqual([0, 1, 1, 1, 3])
  })

  it('can be closed in the settings', async () => {
    actAs('u1')
    await settingsApi.save({ ...(await settingsApi.get()), allowRegistration: false })
    actAs(undefined)
    open('/register', null)
    await screen.findByText(/Registration is closed/)
    expect(screen.queryByLabelText('First name')).toBeNull()
  })

  it('links to the terms and the privacy policy, which are placeholders', async () => {
    const view = open('/register', null)
    expect((await screen.findByRole('link', { name: 'terms' })).getAttribute('href')).toBe('/terms')
    view.unmount()
    open('/privacy', null)
    await screen.findByText('This is placeholder text, not a legal document.')
  })
})

describe('the pages a provider leads to', () => {
  it('finishes joining, keeping an address the provider vouches for', async () => {
    joining.registration = { method: 'google', email: 'ada@example.com', emailLocked: true, phone: '', firstName: 'Ada', lastName: 'Byron', requiredFields: [] }
    open('/complete-profile?next=%2Fprofile', null)
    await screen.findByText('Create your account with Google.')
    expect((screen.getByLabelText('Email') as HTMLInputElement).readOnly).toBe(true)
    expect((screen.getByLabelText('First name') as HTMLInputElement).value).toBe('Ada')
    tick(/I accept/)
    press('Create account')
    await heading('Profile')
    expect(where()).toBe('/profile')
  })

  it('says when there is nothing to finish', async () => {
    open('/complete-profile', null)
    await screen.findByText('This sign-up has expired. Start again from the sign-in page.')
    screen.getByRole('link', { name: 'Start again' })
  })

  it('connects a provider once the person signs in to the account', async () => {
    joining.link = { provider: 'google', email: 'viewer@example.com' }
    const { bodies } = watch()
    open('/link-account', null)
    await screen.findByText('viewer@example.com')
    expect((screen.getByLabelText('Email') as HTMLInputElement).value).toBe('viewer@example.com')
    expect(screen.queryByRole('link', { name: 'Continue with Google' })).toBeNull()
    expect(screen.getByRole('link', { name: 'Continue with Microsoft' }).getAttribute('href')).toBe('/api/v1/auth/oauth/microsoft/start?link=1')
    type('Password', 'Demo@12345')
    press('Sign in')
    await heading('Dashboard')
    expect(bodies('/auth/login')).toEqual([{ email: 'viewer@example.com', password: 'Demo@12345', remember: false, link: true }])
  })

  it('explains why a visit led nowhere', async () => {
    const view = open('/auth/callback?error=cancelled', null)
    await screen.findByText('You did not finish signing in with the provider.')
    view.unmount()
    open('/auth/callback?error=%3Cscript%3E&next=%2F%2Fevil.example', null)
    await screen.findByText('We could not sign you in with the provider. Please try again.')
    expect(screen.getByRole('link', { name: 'Continue' }).getAttribute('href')).toBe('/sign-in')
  })
})

describe('confirming an added address', () => {
  it('needs the person signed in to the account', async () => {
    const link = addLink('viewer@example.com', 'confirm')
    const view = open(link, null)
    await screen.findByText('Sign in to your account first, then open the link from your email again.')
    view.unmount()
    open(link, 'viewer')
    click(await screen.findByRole('button', { name: 'Confirm this address' }))
    await screen.findByText('Your email address is confirmed.')
  })

  it('says when the link no longer works', async () => {
    open('/verify-email#token=spent', null)
    await screen.findByText(/This link has expired or was already used/)
  })
})

describe('after signing in', () => {
  it('starts someone without the dashboard on their profile', async () => {
    actAs('u1')
    await fakeServer({ method: 'PUT', path: '/admin/roles/viewer/permissions', body: { permissions: [] } })
    open('/', 'viewer')
    await heading('Leo Martins')
    expect(where()).toBe('/profile')
    expect(within(screen.getByRole('navigation', { name: 'Main' })).queryByRole('link', { name: 'Dashboard' })).toBeNull()
  })
})
