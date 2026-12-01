// Passkeys and the check that a person is asking, with the browser and Cloudflare played by stand-ins. In data.json
// the administrator (u1) has one passkey.
import { screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { turnstile } from '@/components/app/captcha'
import { passkeys } from '@/lib/passkeys'

import { fakeServer, joining } from './fake-api/server'
import { click, open, press, type } from './render'

const password = 'Demo@12345'
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const group = (name: string) => screen.findByRole('group', { name })

function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  return (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body as Record<string, unknown>)
}

/** A browser that has passkeys: it answers with the one named, and makes new ones. */
function browserWithPasskeys(of = 'u1') {
  vi.spyOn(passkeys, 'supported').mockReturnValue(true)
  const get = vi.spyOn(passkeys, 'get').mockResolvedValue({ id: `passkey-of-${of}` } as never)
  const create = vi.spyOn(passkeys, 'create').mockResolvedValue({ id: 'new' } as never)
  return { get, create }
}

/** Cloudflare's widget: `pass` has the person get through it. */
function widget() {
  const shown: { options: Record<string, unknown>; resets: number }[] = []
  vi.spyOn(turnstile, 'load').mockResolvedValue({
    render: (_box, options) => String(shown.push({ options, resets: 0 }) - 1),
    reset: (id) => void shown[Number(id)].resets++,
    remove: () => {},
  })
  const pass = () => (shown.at(-1)!.options.callback as (token: string) => void)('person')
  return { shown, pass }
}

afterEach(() => vi.restoreAllMocks())

describe('passkeys', () => {
  it('sign in from the sign-in page', async () => {
    const { get } = browserWithPasskeys()
    const sent = watch()
    open('/sign-in', null)
    click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))
    await screen.findByRole('button', { name: /^Account of/ })
    expect(get).toHaveBeenCalledWith({ publicKey: { challenge: 'Y2hhbGxlbmdl' } })
    expect(sent('POST', '/auth/passkey')[0]).toMatchObject({ ceremony: 'sign-in', credential: { id: 'passkey-of-u1' } })
  })

  it('say why they did not work', async () => {
    const { get } = browserWithPasskeys()
    get.mockRejectedValueOnce(new Error('The passkey was not used. Try again when you are ready.'))
    open('/sign-in', null)
    click(await screen.findByRole('button', { name: 'Sign in with a passkey' }))
    await screen.findByText('The passkey was not used. Try again when you are ready.')
    get.mockResolvedValueOnce({ id: 'unknown' } as never)
    press('Sign in with a passkey')
    await screen.findByText(/could not be checked/)
  })

  it('are not offered by a browser without them, or where switched off', async () => {
    open('/sign-in', null)
    await screen.findByRole('button', { name: 'Sign in' })
    expect(screen.queryByRole('button', { name: 'Sign in with a passkey' })).toBeNull()
    browserWithPasskeys()
    joining.passkeys = false
    open('/sign-in', null)
    await waitFor(() => expect(screen.getAllByRole('button', { name: 'Sign in' }).length).toBe(2))
    expect(screen.queryByRole('button', { name: 'Sign in with a passkey' })).toBeNull()
  })

  it('take the second step in place of a code', async () => {
    browserWithPasskeys()
    joining.security.u1 = { twoStep: true }
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    type('Email', 'admin@example.com')
    type('Password', password)
    press('Sign in')
    click(await screen.findByRole('button', { name: 'Use a passkey instead' }))
    await screen.findByRole('button', { name: /^Account of/ })
  })

  it('are added with a name after showing who one is, and removed', async () => {
    const { create } = browserWithPasskeys()
    const sent = watch()
    open('/settings/security')
    const laptop = await group('Work laptop')
    within(laptop).getByText('Synced')
    within(laptop).getByText(/Never used/)
    press('Add a passkey')
    const form = await dialog('Add a passkey')
    click(within(form).getByRole('button', { name: 'Continue' }))
    await screen.findByText('Enter a name.')
    type('Name', 'Phone')
    type('Current password', 'wrong')
    click(within(form).getByRole('button', { name: 'Continue' }))
    await screen.findByText('This is not your current password.')
    expect(create).not.toHaveBeenCalled()
    type('Current password', password)
    click(within(form).getByRole('button', { name: 'Continue' }))
    await screen.findByText('The passkey is added.')
    await group('Phone')
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Add a passkey' })).toBeNull())
    expect(sent('POST', '/security/passkeys')[0]).toEqual({ ceremony: 'new', name: 'Phone', credential: { id: 'new' } })

    click(within(laptop).getByRole('button', { name: 'Remove Work laptop' }))
    const asked = await dialog('Remove Work laptop?')
    type('Current password', password)
    click(within(asked).getByRole('button', { name: 'Remove' }))
    await screen.findByText('The passkey is removed.')
    await waitFor(() => expect(screen.queryByRole('group', { name: 'Work laptop' })).toBeNull())
  })
})

describe('the check that a person is asking', () => {
  const fill = async () => {
    await screen.findByLabelText('First name')
    type('First name', 'Nia')
    type('Email', 'nia@example.com')
    type('Password', 'a first long password')
    type('Password again', 'a first long password')
    click(screen.getByRole('checkbox', { name: /I accept/ }))
  }

  it('is on the joining form at once, and its answer is used once', async () => {
    const cloudflare = widget()
    joining.captcha = { siteKey: 'site' }
    const sent = watch()
    open('/register', null)
    await group('Confirm that you are a person')
    expect(cloudflare.shown[0].options).toMatchObject({ sitekey: 'site', action: 'register', language: 'en' })
    await fill()
    press('Create account')
    await screen.findByText('Confirm that you are a person, then try again.')
    cloudflare.pass()
    press('Create account')
    await screen.findByRole('heading', { name: 'Check your email' })
    expect(sent('POST', '/auth/register').map((b) => b.captchaToken)).toEqual([undefined, 'person'])
  })

  it('appears on signing in once the server asks for it', async () => {
    const cloudflare = widget()
    joining.captcha = { siteKey: 'site' }
    joining.asking = true
    open('/sign-in', null)
    await screen.findByLabelText('Email')
    expect(screen.queryByRole('group', { name: 'Confirm that you are a person' })).toBeNull()
    type('Email', 'admin@example.com')
    type('Password', password)
    press('Sign in')
    await group('Confirm that you are a person')
    await waitFor(() => expect(cloudflare.shown).toHaveLength(1))
    expect(cloudflare.shown[0].options.action).toBe('sign_in')
    // An answer works once: after a try that fails, the widget starts again and the old answer is not sent.
    cloudflare.pass()
    type('Password', 'wrong password')
    press('Sign in')
    await screen.findByText('Email or password is wrong.')
    await waitFor(() => expect(cloudflare.shown[0].resets).toBe(1))
    type('Password', password)
    press('Sign in')
    await screen.findByText('Confirm that you are a person, then try again.')
    cloudflare.pass()
    press('Sign in')
    await screen.findByRole('button', { name: /^Account of/ })
  })

  it('says when it cannot be loaded, and is nowhere without a key', async () => {
    const load = vi.spyOn(turnstile, 'load').mockRejectedValue(new Error('turnstile'))
    open('/register', null)
    await screen.findByLabelText('First name')
    expect(load).not.toHaveBeenCalled()
    joining.captcha = { siteKey: 'site' }
    open('/register', null)
    await screen.findByText(/could not be loaded/)
  })
})
