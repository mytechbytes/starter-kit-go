// A team's API keys and webhooks. In data.json the administrator (u1) owns Design (t1), the manager (u2) is its Team
// Admin, and the viewer (u3) is a Member, who has no part in either.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { switches } from '@/test/fake-api/features'
import { answer, click, open, press, type, where } from '@/test/render'

import { integrations } from './fake'

const password = 'Demo@12345'
const dialog = (name: string | RegExp) => screen.findByRole('dialog', { name })
const group = (name: string) => screen.findByRole('group', { name })
const tick = (within_: HTMLElement, name: RegExp) => click(within(within_).getByRole('checkbox', { name }))

describe('API keys', () => {
  it('lists them, makes one that is shown once, and revokes it', async () => {
    open('/teams/t1/api-keys')
    const old = await group('Old script')
    within(old).getByText('Revoked')
    expect(within(old).queryByRole('button', { name: /Revoke/ })).toBeNull()
    within(await group('Nightly sync')).getByText(/View the team, View members and invitations/)

    press('Create API key')
    const form = await dialog('Create API key')
    // Viewing the team comes with every key; what no key may do is not offered.
    expect(within(form).getByRole('checkbox', { name: 'View the team' }).getAttribute('aria-disabled')).toBe('true')
    expect(within(form).queryByRole('checkbox', { name: /Transfer ownership|Archive|API keys/ })).toBeNull()
    click(within(form).getByRole('button', { name: 'Create key' }))
    await screen.findByText('Enter a name.')
    type('Name', 'Reporting')
    tick(form, /View invoices/)
    type('Current password', 'wrong')
    click(within(form).getByRole('button', { name: 'Create key' }))
    await screen.findByText('This is not your current password.')
    type('Current password', password)
    click(within(form).getByRole('button', { name: 'Create key' }))

    const shown = await dialog('Your new API key')
    const key = within(shown).getByLabelText('Your new API key').textContent!
    expect(key).toMatch(/^sk_/)
    click(within(shown).getByRole('button', { name: 'I have saved it' }))
    await waitFor(() => expect(screen.queryByText(key)).toBeNull())
    expect(integrations.keys.t1[0]).toMatchObject({ name: 'Reporting', permissions: ['team:teams.team.read', 'team:billing.invoice.read'], ratePerMinute: 120 })

    const made = await group('Reporting')
    click(within(made).getByRole('button', { name: 'Revoke Reporting' }))
    await answer('Revoke')
    await screen.findByText('Revoked Reporting.')
    await waitFor(() => within(screen.getByRole('group', { name: 'Reporting' })).getByText('Revoked'))
  })

  it('are no business of an ordinary member', async () => {
    open('/teams/t1/api-keys', 'viewer')
    await screen.findByText('You cannot open this page')
  })

  it('are gone from the screens while switched off', async () => {
    switches.flags.find((f) => f.key === 'integrations')!.enabled = false
    open('/teams/t1/members')
    await screen.findByRole('heading', { name: 'Members' })
    await screen.findByRole('link', { name: 'Roles' })
    expect(screen.queryByRole('link', { name: 'API keys' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'Webhooks' })).toBeNull()
  })
})

describe('webhooks', () => {
  it('adds one, showing its secret once', async () => {
    open('/teams/t1/webhooks', 'manager')
    within(await group('Our system')).getByText('https://hooks.example.com/in')
    press('Add webhook')
    const form = await dialog('Add webhook')
    type('Address', 'http://example.com')
    type('Current password', password)
    click(within(form).getByRole('button', { name: 'Add' }))
    await screen.findByText('Choose at least one event.')
    tick(form, /Member removed/)
    click(within(form).getByRole('button', { name: 'Add' }))
    await screen.findByText('Enter an https address on the public internet.')
    type('Address', 'https://example.com/hook')
    click(within(form).getByRole('button', { name: 'Add' }))
    const shown = await dialog('Signing secret')
    expect(within(shown).getByLabelText('Signing secret').textContent).toMatch(/^whsec_/)
    click(within(shown).getByRole('button', { name: 'I have saved it' }))
    await group('https://example.com/hook')
  })

  it('shows what was sent, tests, switches off and deletes', async () => {
    open('/teams/t1/webhooks/hook-1')
    await screen.findByRole('heading', { level: 1, name: 'Our system' })
    await screen.findByText('Could not connect.')
    screen.getByText('Answered 200.')

    press('Send a test')
    await screen.findByText('A test message is on its way.')
    await screen.findByText('webhook.ping')

    click(await screen.findByRole('button', { name: /^Actions for Team details changed/ }))
    click(await screen.findByRole('menuitem', { name: 'See what was sent' }))
    within(await dialog('What was sent')).getByText(/"type": "team.updated"/)
    press('Close')
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'What was sent' })).toBeNull())

    press('Switch off')
    await screen.findByText('Switched off.')
    await waitFor(() => expect((screen.getByRole('button', { name: 'Send a test' }) as HTMLButtonElement).disabled).toBe(true))

    press('Delete')
    await answer('Delete')
    await screen.findByText('The webhook is deleted.')
    await waitFor(() => expect(where()).toBe('/teams/t1/webhooks'))
    await screen.findByText('No webhooks yet.')
  })

  it('changes one after asking who is there, and takes over a stopped one', async () => {
    integrations.hooks.t1[0].stopped = true
    open('/teams/t1/webhooks/hook-1', 'manager')
    await screen.findByText(/Whoever set this up can no longer do so/)
    press('Take over')
    await screen.findByText('The webhook is saved.')
    await waitFor(() => expect(screen.queryByText(/Whoever set this up/)).toBeNull())

    press('Edit')
    const form = await dialog('Edit webhook')
    type('Description', 'Warehouse')
    type('Current password', password)
    click(within(form).getByRole('button', { name: 'Save' }))
    await screen.findByRole('heading', { level: 1, name: 'Warehouse' })

    press('New secret')
    const asked = await dialog('Make a new signing secret?')
    type('Current password', password)
    click(within(asked).getByRole('button', { name: 'Make a new secret' }))
    expect(within(await dialog('Signing secret')).getByLabelText('Signing secret').textContent).toMatch(/^whsec_/)
  })

  it('says when there is none such', async () => {
    open('/teams/t1/webhooks/nothing')
    await screen.findByText('There is no such webhook.')
  })
})
