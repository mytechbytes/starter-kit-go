// Deleted accounts, the members of any team, the messages sent and the audit log's file.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { allTeamsApi, usersApi } from '@/api'

import { actAs, mailedLink } from './fake-api/server'
import { choose, click, open, press, type, where } from './render'

const row = async (text: string) => (await screen.findByText(text)).closest('tr')!
const inDialog = async (button: string, role: 'dialog' | 'alertdialog' = 'dialog') =>
  click(within(await screen.findByRole(role)).getByRole('button', { name: button }))
async function act(name: string, action: string) {
  click(await screen.findByRole('button', { name: `Actions for ${name}` }))
  click(await screen.findByRole('menuitem', { name: action }))
}
const members = async () => {
  actAs('u1')
  return (await allTeamsApi.members('t1', { page: 1, pageSize: 100, sort: 'name', search: '', filters: {} })).items
}

describe('deleted accounts', () => {
  it('are reached from the users, restored and erased', async () => {
    actAs('u1')
    const [asha, ben] = [await usersApi.get('u4'), await usersApi.get('u5')]
    await usersApi.remove('u4')
    await usersApi.remove('u5')
    open('/users')
    click(await screen.findByRole('link', { name: 'Deleted accounts' }))
    await waitFor(() => expect(where()).toBe('/users/deleted'))
    await row(asha.user.email!)

    await act(asha.user.name, 'Restore')
    await inDialog('Restore', 'alertdialog')
    await screen.findByText(`Restored ${asha.user.name}.`)
    expect(mailedLink(asha.user.email!, 'invite')).not.toBeNull()

    await act(ben.user.name, 'Erase data')
    await screen.findByRole('dialog', { name: `Erase the data of ${ben.user.name}?` })
    const erase = () => click(within(screen.getByRole('dialog', { name: `Erase the data of ${ben.user.name}?` })).getByRole('button', { name: 'Erase for good' }))
    erase()
    await screen.findByText('Enter your current password.')
    type('Current password', 'Demo@12345')
    erase()
    await screen.findByText('The data is erased.')
    await screen.findByText('No deleted accounts')
  })

  it('are not offered to those who may not delete', async () => {
    open('/users', 'manager')
    await screen.findByRole('heading', { name: 'Users' })
    expect(screen.queryByRole('link', { name: 'Deleted accounts' })).toBeNull()
  })
})

describe('the members of a team, for an administrator', () => {
  it('are added by address and removed', async () => {
    open('/admin/teams/t1')
    click(await screen.findByRole('button', { name: 'Add member' }))
    await screen.findByRole('dialog')
    type('Email', 'nobody@example.com')
    await choose('Role', 'Member')
    await inDialog('Add')
    await screen.findByText('No active account has this address.')
    type('Email', 'asha.okafor@example.com')
    await inDialog('Add')
    await screen.findByText('Added asha.okafor@example.com.')
    expect((await members()).some((m) => m.email === 'asha.okafor@example.com')).toBe(true)
    await act('Asha Okafor', 'Remove')
    await inDialog('Remove', 'alertdialog')
    await screen.findByText('Removed Asha Okafor.')
    expect((await members()).some((m) => m.email === 'asha.okafor@example.com')).toBe(false)
  })
})

describe('sent messages', () => {
  it('say where each went and what went wrong', async () => {
    open('/admin/messages')
    await row('viewer@example.com')
    await act('the message to +919000000000', 'Details')
    await screen.findByText('the provider refused the number')
  })

  it('are narrowed by how they stand', async () => {
    open('/admin/messages?status=failed')
    await row('+919000000000')
    expect(screen.queryByText('viewer@example.com')).toBeNull()
  })

  it('are kept from those without the permission', async () => {
    open('/admin/messages', 'manager')
    await screen.findByText('You cannot open this page')
  })
})

describe('the audit log', () => {
  it('saves what the search finds as a file', async () => {
    const opened: string[] = []
    const clicked = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      opened.push(this.getAttribute('href')!)
    })
    open('/admin/audit?category=account&q=suspended')
    await screen.findByText('suspended an account')
    press('Export what is shown as a file')
    await waitFor(() => expect(opened).toEqual(['/api/v1/admin/audit/export?q=suspended&category=account']))
    clicked.mockRestore()
  })
})
