// Administration: one account from every side, every team, the audit log and the platform's settings. In data.json the
// administrator (u1) holds everything; the manager (u2) looks after users but cannot delete them or reach the
// administrator; the viewer (u3) only looks.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { allTeamsApi, settingsApi, usersApi } from '@/api'
import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'
import { when } from '@/lib/format'

import { actAs, fakeServer, mailedLink } from './fake-api/server'
import { answer, choose, click, open, press, type, where } from './render'

const heading = (name: string | RegExp) => screen.findByRole('heading', { name })
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const group = (name: string) => screen.findByRole('group', { name })
const row = async (text: string) => (await screen.findByText(text)).closest('tr')!
const menu = () => within(screen.getByRole('navigation', { name: 'Main' }))
const tab = (name: string) => click(within(screen.getByRole('navigation', { name: 'User sections' })).getByRole('link', { name }))

async function act(name: string, action: string) {
  click(await screen.findByRole('button', { name: `Actions for ${name}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}

function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  const requests = () => sent.mock.calls.map(([r]) => r as Sent)
  return { requests, bodies: (method: string, path: string) => requests().filter((r) => r.method === method && r.path === path).map((r) => r.body) }
}

describe('one account', () => {
  it('is seen from every side, each asked for when opened', async () => {
    const { requests } = watch()
    open('/users/u2')
    await heading('Priya Menon')
    expect(requests().filter((r) => r.path.startsWith('/admin/users/u2/'))).toEqual([])
    tab('Teams')
    await screen.findByRole('link', { name: 'Support' })
    screen.getByText('Owner')
    tab('Activity')
    await screen.findByText(/suspended an account/)
    expect(screen.getByRole('link', { name: 'See them in the audit log' }).getAttribute('href')).toBe('/admin/audit?userId=u2')
    tab('Sessions')
    await screen.findByText('Firefox on Linux')
    tab('Registration')
    await screen.findByText('Joined by themself')
    screen.getByText(/Terms 1 on/)
    expect(where()).toBe('/users/u2?tab=registration')
  })

  it('is suspended, let back and sent a password link from its page', async () => {
    open('/users/u4')
    await heading('Asha Okafor')
    press('Send password reset')
    await answer('Send')
    await screen.findByText(/^A link was sent to asha\.okafor@example\.com\.$/)
    expect(mailedLink('asha.okafor@example.com', 'reset')).not.toBeNull()
    press('Suspend')
    await answer('Suspend')
    await screen.findByText('Suspended Asha Okafor.')
    await screen.findByRole('button', { name: 'Activate' })
    expect(screen.queryByRole('button', { name: 'Send password reset' })).toBeNull()
    press('Activate')
    await screen.findByText('Activated Asha Okafor.')
    await screen.findByRole('button', { name: 'Suspend' })
  })

  it('keeps its address until the new one is confirmed', async () => {
    const { bodies } = watch()
    open('/users/u4')
    await heading('Asha Okafor')
    type('Email', 'asha@new.example.com')
    type('Company', 'Acme')
    press('Save changes')
    await screen.findByText(/A link was sent to asha@new\.example\.com\. The address changes when Asha Okafor follows it\./)
    await waitFor(() => expect((screen.getByLabelText('Email') as HTMLInputElement).value).toBe('asha.okafor@example.com'))
    expect(bodies('PATCH', '/admin/users/u4')[0]).toMatchObject({ email: 'asha@new.example.com', company: 'Acme', roleId: 'manager' })
  })

  it('offers nothing on someone who can do more than the one looking', async () => {
    open('/users/u1', 'manager')
    await screen.findByText('This person can do more than you can, so you cannot change their account.')
    for (const name of ['Suspend', 'Deactivate', 'Delete', 'Send password reset', 'Sign out everywhere']) {
      expect(screen.queryByRole('button', { name }), name).toBeNull()
    }
  })

  it('does not let one change one’s own role or address', async () => {
    open('/users/u1')
    await heading('Sam Taylor')
    expect((screen.getByLabelText('Email') as HTMLInputElement).readOnly).toBe(true)
    expect(screen.getByRole('combobox', { name: 'Role' }).hasAttribute('data-disabled')).toBe(true)
    expect(screen.queryByRole('button', { name: 'Delete' })).toBeNull()
  })

  it('says why the owner of a shared team cannot be deleted', async () => {
    // Design, which others are in, is handed to Priya first.
    actAs('u1')
    await allTeamsApi.transfer('t1', 'm2')
    open('/users?q=priya')
    await screen.findByRole('link', { name: 'Priya Menon' })
    await act('Priya Menon', 'Delete')
    await answer('Delete')
    await screen.findAllByText(/This person owns Design, which others belong to/)
    screen.getByRole('link', { name: 'Priya Menon' })
  })
})

describe('every team', () => {
  it('is listed, narrowed and opened', async () => {
    open('/admin/teams')
    await screen.findByRole('link', { name: 'Support' })
    await screen.findByRole('link', { name: 'Design' })
    click(screen.getByRole('link', { name: 'Design' }))
    await heading('Design')
    await screen.findByText(/Owned by Sam Taylor · 3 members/)
    await screen.findByRole('link', { name: 'Leo Martins' })
  })

  it('is handed to another member', async () => {
    open('/admin/teams/t1')
    await screen.findByRole('link', { name: 'Leo Martins' })
    // The owner has nothing done to them here.
    expect(screen.queryByRole('button', { name: 'Actions for Sam Taylor' })).toBeNull()
    await act('Priya Menon', 'Make owner')
    await answer('Make owner')
    await screen.findByText('Priya Menon now owns Design.')
    await screen.findByText(/Owned by Priya Menon/)
  })

  it('is archived, restored and deleted', async () => {
    open('/admin/teams/t1')
    await heading('Design')
    press('Archive')
    await answer('Archive')
    await screen.findByText('Archived Design.')
    await screen.findByRole('button', { name: 'Restore' })
    press('Restore')
    await screen.findByText('Restored Design.')
    press('Delete')
    await answer('Delete')
    await waitFor(() => expect(where()).toBe('/admin/teams'))
    actAs('u1')
    await expect(allTeamsApi.get('t1')).rejects.toMatchObject({ status: 404 })
  })

  it('is closed to those without the permission', async () => {
    open('/admin/teams', 'manager')
    await screen.findByText('You cannot open this page')
    expect(menu().queryByRole('link', { name: 'Teams' })).toBeNull()
    expect(menu().queryByRole('link', { name: 'Audit log' })).toBeNull()
  })
})

describe('the audit log', () => {
  it('lists what happened, with the details of an entry', async () => {
    open('/admin/audit')
    await screen.findByText('suspended an account')
    within(await row('recorded a payment')).getByText('Design')
    // As the screens write it: in the reader's time zone, not that of the computer the test runs on.
    await act(`the entry of ${when('2026-11-20T09:00:00Z')}`, 'Details')
    const entry = within(await dialog('Entry'))
    entry.getByText('settings.changed')
    expect(entry.getByLabelText('Details recorded').textContent).toContain('workspace_name')
  })

  it('narrows by kind, and to one person', async () => {
    const { requests } = watch()
    open('/admin/audit?userId=u4')
    await screen.findByText('What one person did, and what was done to their account.')
    await screen.findByText('suspended an account')
    expect(screen.queryByText('recorded a payment')).toBeNull()
    press('Show everyone')
    await screen.findByText('recorded a payment')
    press('Filters')
    await screen.findByRole('dialog')
    await choose('Kind', 'Teams')
    await waitFor(() => expect(screen.queryByText('suspended an account')).toBeNull())
    await choose('Period', 'Last 7 days')
    await waitFor(() => expect(requests().at(-1)?.query?.from).toMatch(/^\d{4}-\d{2}-\d{2}$/))
    expect(requests().at(-1)?.query).not.toHaveProperty('period')
  })
})

describe('the platform settings', () => {
  it('saves a switch and a chosen role, whole', async () => {
    const { bodies } = watch()
    open('/settings/workspace')
    click(await screen.findByRole('switch', { name: 'Require: Company' }))
    await screen.findByText('Settings saved.')
    expect(bodies('PUT', '/admin/settings')[0]).toMatchObject({ requiredFields: ['company'], workspaceName: 'Acme Media' })
    click(within(await group('Role for new members')).getByRole('button', { name: /Edit/ }))
    await dialog(/Edit role for new members/)
    await choose('Role for new members', 'Team Admin')
    press('Save')
    await waitFor(async () => within(await group('Role for new members')).getByText('Team Admin'))
  })

  it('offers newcomers only a role that holds nothing on the platform', async () => {
    open('/settings/workspace')
    click(within(await group('Role for new accounts')).getByRole('button', { name: /Edit/ }))
    await dialog(/Edit role for new accounts/)
    click(screen.getByRole('combobox', { name: 'Role for new accounts' }))
    await waitFor(() => expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['User']))
  })

  it('adds, changes and removes a profile field, showing refusals at the input', async () => {
    open('/settings/workspace')
    await group('Employee number')
    press('Add field')
    await dialog('Add profile field')
    const add = () => click(within(screen.getByRole('dialog', { name: 'Add profile field' })).getByRole('button', { name: 'Add field' }))
    type('Label', 'Shirt size')
    type('Key', 'employeeId')
    add()
    await screen.findByText('Another field has this key.')
    type('Key', 'taken')
    add()
    await screen.findByText('The server keeps this key for itself.')
    type('Key', 'size')
    await choose('Holds', 'A choice')
    add()
    await screen.findByText('Add at least one choice.')
    screen.getByLabelText('Choices', { selector: 'textarea' })
    fireEvent.change(screen.getByLabelText('Choices', { selector: 'textarea' }), { target: { value: 'S\n\nM' } })
    add()
    within(await group('Shirt size')).getByText('A choice: S, M')

    press('Edit Shirt size')
    await dialog('Change Shirt size')
    expect((screen.getByLabelText('Key') as HTMLInputElement).readOnly).toBe(true)
    type('Label', 'Size')
    press('Save')
    await group('Size')
    press('Remove Size')
    await answer('Remove')
    await waitFor(() => expect(screen.queryByRole('group', { name: 'Size' })).toBeNull())
    actAs('u1')
    expect((await settingsApi.get()).profileFields.map((f) => f.key)).toEqual(['employeeId'])
  })

  it('is read-only for someone who may only look', async () => {
    open('/settings/workspace', 'manager')
    await group('Workspace name')
    expect(screen.queryByRole('button', { name: /Edit|Remove|Add field/ })).toBeNull()
    expect(screen.getByRole('switch', { name: 'Allow registration' }).hasAttribute('data-disabled')).toBe(true)
  })

  it('lets an account be added with the usual role', async () => {
    actAs('u1')
    const made = await usersApi.create({ name: 'Usual', email: 'usual@example.com', roleId: '' })
    expect(made.user.roleName).toBe('User')
  })
})
