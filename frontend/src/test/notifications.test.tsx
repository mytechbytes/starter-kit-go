// Notifications: the bell, the page of all of them, what one chooses to receive, invitations to oneself and the wording
// of messages. In data.json the administrator (u1) has three unread notifications and one read.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { notificationsApi, teamsApi, templatesApi } from '@/api'

import { actAs, news } from './fake-api/server'
import { answer, choose, click, open, press, type, where } from './render'

const bell = (unread: number) => screen.findByRole('button', { name: `Notifications, ${unread} unread` })
const row = async (text: string) => (await screen.findByText(text)).closest('tr')!
const all = { page: 1, pageSize: 100, sort: '-createdAt', search: '', filters: {} }

async function act(name: string, action: string) {
  click(await screen.findByRole('button', { name: `Actions for ${name}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}

describe('the bell', () => {
  it('hears of news at once', async () => {
    open('/theme')
    await bell(3)
    news('u1', 'Your role in Design changed')
    await bell(4)
    click(await bell(4))
    await screen.findByRole('menuitem', { name: /Your role in Design changed/ })
  })

  it('reads the session again when there is news, as one’s teams may have changed', async () => {
    open('/theme', 'viewer')
    await screen.findByRole('button', { name: /^Current team: Design,.*Switch team$/ })
    await bell(0)
    actAs('u1')
    await teamsApi.changeRole('t1', 'm3', 'team-admin')
    actAs('u3')
    news('u3', 'Your role in Design changed')
    await waitFor(() => expect(screen.getByRole('button', { name: /^Current team: Design,.*Switch team$/ }).textContent).toContain('Team Admin'))
  })

  it('leads to all notifications', async () => {
    open('/theme')
    click(await bell(3))
    click(await screen.findByRole('menuitem', { name: 'View all notifications' }))
    await screen.findByRole('heading', { name: 'Notifications' })
    expect(where()).toBe('/notifications')
  })
})

describe('all notifications', () => {
  it('lists them, and marks, archives, restores and deletes them', async () => {
    open('/notifications')
    await row('Welcome to Starter Kit')
    within(await row('New sign-in to your account')).getByText('New')

    await act('New sign-in to your account', 'Mark as read')
    await bell(2)
    await waitFor(async () => expect(within(await row('New sign-in to your account')).queryByText('New')).toBeNull())
    await act('New sign-in to your account', 'Mark as unread')
    await bell(3)

    await act('New sign-in to your account', 'Archive')
    await screen.findByText('The notification is archived.')
    await bell(2)
    await waitFor(() => expect(screen.queryByText('New sign-in to your account')).toBeNull())

    click(screen.getByRole('link', { name: 'Archived' }))
    await act('New sign-in to your account', 'Move to inbox')
    await screen.findByText('Nothing is archived')

    click(screen.getByRole('link', { name: 'Inbox' }))
    await act('New sign-in to your account', 'Delete')
    await answer('Delete')
    await screen.findByText('The notification is deleted.')
    actAs('u1')
    await expect(notificationsApi.list({ ...all, filters: { status: 'all' } })).resolves.toMatchObject({ total: 3 })
  })

  it('shows the unread on their own tab, and marks all as read', async () => {
    open('/notifications?tab=unread')
    await row('Leo Martins joined Design')
    expect(screen.queryByText('Welcome to Starter Kit')).toBeNull()
    press('Mark all as read')
    await screen.findByText('You have read everything')
    await bell(0)
  })

  it('does one thing to several ticked rows', async () => {
    open('/notifications')
    await row('Welcome to Starter Kit')
    click(screen.getByRole('checkbox', { name: 'Select all on this page' }))
    const chosen = await screen.findByRole('region', { name: 'Selected rows' })
    click(within(chosen).getByRole('button', { name: 'Archive' }))
    await screen.findByText('4 notifications are archived.')
    await bell(0)
  })

  it('opens where one leads', async () => {
    open('/notifications')
    click(await screen.findByRole('link', { name: 'Leo Martins joined Design' }))
    // The page's code is fetched the first time it is opened.
    await waitFor(() => expect(where()).toBe('/teams/t1/members'), { timeout: 5000 })
    await bell(2)
  })

  it('are narrowed to one kind of news', async () => {
    open('/notifications')
    await row('Welcome to Starter Kit')
    press(/^Filters/)
    await choose('About', 'Security')
    await waitFor(() => expect(screen.queryByText('Welcome to Starter Kit')).toBeNull())
  })

  it('shows nobody another’s', async () => {
    open('/notifications', 'viewer')
    await screen.findByText('Nothing here yet')
  })
})

describe('what one receives', () => {
  it('is chosen with a switch for each kind and way, saved at once', async () => {
    open('/settings/notifications', 'viewer')
    const box = (name: string) => screen.getByRole('switch', { name })
    await screen.findByRole('switch', { name: 'Teams: Email' })
    expect(box('Security alerts: Email').getAttribute('aria-disabled')).toBe('true')
    expect(box('Security alerts: Email').getAttribute('aria-checked')).toBe('true')
    // The viewer has no mobile number.
    expect(box('Teams: Text message').getAttribute('aria-disabled')).toBe('true')
    screen.getAllByText('Needs a mobile number')

    click(box('Teams: Email'))
    await waitFor(async () => {
      actAs('u3')
      const { categories } = await notificationsApi.preferences()
      expect(categories.find((c) => c.key === 'team')!.channels.find((c) => c.channel === 'email')!.enabled).toBe(false)
    })
    await waitFor(() => expect(box('Teams: Email').getAttribute('aria-checked')).toBe('false'))
  })
})

describe('invitations to oneself', () => {
  async function invite() {
    actAs('u2')
    await teamsApi.invite('t2', { email: 'admin@example.com', roleId: 'team-member', expiresInDays: 7 })
    actAs('u1')
  }

  it('wait under the teams, and are accepted there', async () => {
    await invite()
    open('/settings/teams')
    const invitation = await screen.findByRole('group', { name: 'Invitation to Support' })
    within(invitation).getByText(/Priya Menon invites you as Member/)
    await bell(4)
    click(within(invitation).getByRole('button', { name: 'Accept' }))
    await screen.findByRole('heading', { level: 1, name: 'Support' })
    await screen.findByRole('button', { name: /^Current team: Support,.*Switch team$/ })
  })

  it('can be declined there', async () => {
    await invite()
    open('/settings/teams')
    const invitation = await screen.findByRole('group', { name: 'Invitation to Support' })
    click(within(invitation).getByRole('button', { name: 'Decline' }))
    await answer('Decline')
    await screen.findByText('Invitation declined.')
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Invitations for you' })).toBeNull())
  })

  it('appear while one is looking', async () => {
    open('/settings/teams')
    await screen.findByRole('group', { name: 'Design' })
    expect(screen.queryByRole('region', { name: 'Invitations for you' })).toBeNull()
    await invite()
    await screen.findByRole('group', { name: 'Invitation to Support' })
  })
})

describe('message templates', () => {
  it('are listed for those who may see them', async () => {
    open('/admin/templates')
    await screen.findByRole('heading', { name: 'Message templates' })
    click(await screen.findByRole('link', { name: 'Open Reset a password, Email' }))
    await screen.findByRole('heading', { name: 'Reset a password' })
    expect(where()).toBe('/admin/templates/auth.reset_password/email')
  })

  it('are reworded, previewed and put back', async () => {
    open('/admin/templates/auth.reset_password/email')
    await screen.findByLabelText('Subject')
    screen.getByText('Required')
    type('Subject', 'Our own words for {{.Name}}')
    const message = screen.getByLabelText('Message', { selector: 'textarea' })
    const { fireEvent } = await import('@testing-library/react')
    fireEvent.change(message, { target: { value: 'No link here' } })
    press('Preview')
    await screen.findByText('Keep {{.Link}}: the message is no use without it.')
    fireEvent.change(message, { target: { value: 'Dear {{.Name}}: {{.Link}}' } })
    press('Preview')
    const preview = await screen.findByRole('region', { name: 'Preview' })
    within(preview).getByText('Our own words for Sam Taylor')
    press('Save changes')
    await screen.findByText('The wording is saved.')
    click(await screen.findByRole('button', { name: 'Use built-in wording' }))
    await answer('Use built-in')
    await screen.findByText('The built-in wording is in use.')
    await waitFor(() => expect((screen.getByLabelText('Subject') as HTMLInputElement).value).toBe('Choose a new password for {{.App}}'))
    actAs('u1')
    expect((await templatesApi.all('en')).some((t) => t.changed)).toBe(false)
  })

  it('are worded in each language on its own', async () => {
    open('/admin/templates')
    await screen.findByRole('link', { name: 'Open Reset a password, Email' })
    await choose('Language of the messages', 'हिन्दी')
    await waitFor(() => expect(where()).toBe('/admin/templates?language=hi'))
    await screen.findByText('{{.App}} के लिए नया पासवर्ड चुनें')
    click(await screen.findByRole('link', { name: 'Open Reset a password, Email' }))
    await waitFor(() => expect(where()).toBe('/admin/templates/auth.reset_password/email?language=hi'))
    await waitFor(() => expect((screen.getByLabelText('Subject') as HTMLInputElement).value).toBe('{{.App}} के लिए नया पासवर्ड चुनें'))
    type('Subject', 'हमारे शब्द, {{.Name}}')
    press('Save changes')
    await screen.findByText('The wording is saved.')
    actAs('u1')
    expect((await templatesApi.all('hi')).filter((t) => t.changed)).toHaveLength(1)
    expect((await templatesApi.all('en')).some((t) => t.changed)).toBe(false)
    // The way back stays in the same language.
    click(screen.getByRole('link', { name: /Message templates/ }))
    await waitFor(() => expect(where()).toBe('/admin/templates?language=hi'))
  })

  it('has no subject for a text message', async () => {
    open('/admin/templates/auth.sign_in_code/sms')
    await screen.findByLabelText('Message', { selector: 'textarea' })
    expect(screen.queryByLabelText('Subject')).toBeNull()
  })

  it('are kept from everyone else', async () => {
    open('/admin/templates', 'viewer')
    await screen.findByText('You cannot open this page')
  })
})

describe('a list', () => {
  it('keeps what is on the screen when it draws again, so that a click is not lost', async () => {
    open('/roles')
    const link = await screen.findByRole('link', { name: 'Manager' })
    press('Add role') // the page draws itself again
    await screen.findByRole('dialog', { name: 'Add role' })
    expect(link.isConnected).toBe(true)
  })
})
