// Support: deleted teams, seeing as someone else and pushed notifications.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { allTeamsApi, authApi, featuresApi, usersApi, wordingApi } from '@/api'
import { setTransport, whenViewEnded } from '@/api/client'
import { page } from '@/components/app/crash'
import { PushRefused, browserPush } from '@/lib/push'

import { actAs, support } from './fake-api/server'
import { act, answer, click, open, press, row, show, where } from './render'

const inDialog = (button: string, role: 'dialog' | 'alertdialog' = 'dialog') => answer(button, role)

describe('deleted teams', () => {
  it('are reached from the teams and restored', async () => {
    actAs('u1')
    const team = await allTeamsApi.get('t1')
    await allTeamsApi.remove('t1')
    open('/admin/teams')
    click(await screen.findByRole('link', { name: 'Deleted teams' }))
    await waitFor(() => expect(where()).toBe('/admin/teams/deleted'))
    await row(team.name)
    await act(team.name, 'Restore')
    await inDialog('Restore', 'alertdialog')
    await screen.findByText(`Restored ${team.name}.`)
    await screen.findByText('No deleted teams')
    actAs('u1')
    expect((await allTeamsApi.get('t1')).name).toBe(team.name)
  })

  it('are not offered to those who may not restore', async () => {
    open('/admin/teams/deleted', 'manager')
    await screen.findByText('You cannot open this page')
  })
})

const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })

describe('viewing as someone else', () => {
  it('starts with a reason and proof, shows plainly, and stops', async () => {
    const go = vi.spyOn(page, 'go').mockImplementation(() => {})
    actAs('u1')
    const { user } = await usersApi.get('u3')
    const first = open('/users/u3?tab=registration')
    click(await screen.findByRole('button', { name: 'View as user' }))
    const dialog = await screen.findByRole('dialog', { name: `View as ${user.name}?` })
    const start = () => click(within(dialog).getByRole('button', { name: 'Start viewing' }))
    start()
    await screen.findByText('Say why, in at least 5 characters.')
    type('Why', 'Helping with an invoice')
    type('Current password', 'Demo@12345')
    start()
    await waitFor(() => expect(go).toHaveBeenCalledWith('/'))
    first.unmount()

    // As the application starts again, it is the other person's.
    show('/settings')
    await screen.findByText(`You are viewing as ${user.name}. Nothing can be changed.`)
    await expect(featuresApi.all()).rejects.toMatchObject({ status: 403 })
    await expect(wordingApi.choose('hi')).rejects.toMatchObject({ code: 'view_only' })
    press('Stop viewing')
    await waitFor(() => expect(go).toHaveBeenLastCalledWith('/users/u3'))
    expect((await authApi.me()).support).toBeNull()
    go.mockRestore()
  })

  it('is not offered to those who may not, or of those who cannot be viewed', async () => {
    open('/users/u3?tab=registration', 'manager')
    await screen.findByText('Two-step verification:')
    expect(screen.queryByRole('button', { name: 'View as user' })).toBeNull()
  })

  it('reloads when the server says it has ended, and asks nothing again', async () => {
    const ended = vi.fn()
    const asked: string[] = []
    setTransport(async (request) => {
      asked.push(request.path)
      return { status: 401, body: { error: { code: 'support_ended', message: 'The view of this account has ended.' } } }
    })
    whenViewEnded(ended)
    await expect(wordingApi.choose('hi')).rejects.toMatchObject({ code: 'support_ended' })
    expect(ended).toHaveBeenCalledOnce()
    expect(asked).toEqual(['/profile/language'])
  })
})

describe('pushed notifications', () => {
  const subscription = { endpoint: 'https://push.example.com/1', p256dh: 'key', auth: 'secret' }
  /** Stands for a browser that can be pushed to. */
  function browser(permission: 'allows' | 'refuses' = 'allows') {
    let held: typeof subscription | null = null
    vi.spyOn(browserPush, 'possible').mockReturnValue(true)
    vi.spyOn(browserPush, 'current').mockImplementation(async () => held)
    vi.spyOn(browserPush, 'subscribe').mockImplementation(async () => {
      if (permission === 'refuses') throw new PushRefused()
      return (held = subscription)
    })
    const unsubscribe = vi.spyOn(browserPush, 'unsubscribe').mockImplementation(async () => {
      held = null
    })
    return { unsubscribe, hold: () => (held = subscription) }
  }
  afterEach(() => vi.restoreAllMocks())
  const box = () => screen.findByRole('switch', { name: 'Teams: Browser' })

  it('are turned on and off for this device, and chosen like the rest', async () => {
    browser()
    open('/settings/notifications')
    expect((await box()).getAttribute('aria-disabled')).toBe('true')
    click(await screen.findByRole('button', { name: 'Turn on' }))
    await screen.findByText('Notifications will show on this device.')
    await waitFor(async () => expect((await box()).getAttribute('aria-disabled')).not.toBe('true'))
    await screen.findByText('Chrome on macOS')
    click(await box())
    await waitFor(async () => expect((await box()).getAttribute('aria-checked')).toBe('false'))
    click(await screen.findByRole('button', { name: 'Turn off' }))
    await screen.findByText('Notifications no longer show on this device.')
    await waitFor(() => expect(screen.queryByText('Chrome on macOS')).toBeNull())
    expect(support.push.devices).toHaveLength(0)
  })

  it('say so when the browser refuses', async () => {
    browser('refuses')
    open('/settings/notifications')
    click(await screen.findByRole('button', { name: 'Turn on' }))
    await screen.findAllByText(/^The browser did not allow notifications/)
    expect(support.push.devices).toHaveLength(0)
  })

  it('stop on a browser someone else left taking them', async () => {
    const left = browser()
    left.hold()
    support.push.devices = [{ id: 'pd-1', userId: 'u2', endpoint: subscription.endpoint, name: 'Chrome on macOS', createdAt: '2026-11-01T00:00:00Z', sessionOf: 'u2' }]
    open('/settings')
    await waitFor(() => expect(left.unsubscribe).toHaveBeenCalled())
    expect(support.push.devices[0].userId).toBe('u2')
  })

  it('stop when the person signs out', async () => {
    const used = browser()
    used.hold()
    support.push.devices = [{ id: 'pd-1', userId: 'u1', endpoint: subscription.endpoint, name: 'Chrome on macOS', createdAt: '2026-11-01T00:00:00Z', sessionOf: 'u1' }]
    open('/settings')
    click(await screen.findByRole('button', { name: /^Account of / }))
    click(await screen.findByRole('menuitem', { name: 'Sign out' }))
    await waitFor(() => expect(used.unsubscribe).toHaveBeenCalled())
  })

  it('are not mentioned where they are not set up', async () => {
    support.push.available = false
    open('/settings/notifications')
    await screen.findByRole('switch', { name: 'Teams: Email' })
    expect(screen.queryByText('Notifications on this device')).toBeNull()
    expect(screen.queryByRole('switch', { name: 'Teams: Browser' })).toBeNull()
  })
})
