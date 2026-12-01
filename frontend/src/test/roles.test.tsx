// Roles and what they may do.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { rolesApi } from '@/api'

import { actAs } from './fake-api/server'
import { answer, choose, click, open, press, type, where } from './render'

const box = (name: string) => screen.getByRole('checkbox', { name })
const ticked = (name: string) => box(name).getAttribute('aria-checked') === 'true'
const disabled = (name: string) => box(name).getAttribute('aria-disabled') === 'true'
const row = async (name: string) => (await screen.findByRole('link', { name })).closest('tr')!

describe('roles', () => {
  it('lists platform and team roles with their size and who holds them', async () => {
    open('/roles')
    const manager = await row('Manager')
    within(manager).getByText('12 permissions')
    within(manager).getByText('Custom')
    within(manager).getByText('Platform')
    within(await row('Team Admin')).getByText('Team')
  })

  it('narrows to one kind', async () => {
    open('/roles?scope=team')
    await row('Team Owner')
    expect(screen.queryByRole('link', { name: 'Manager' })).toBeNull()
  })

  it('adds one of either kind, refusing a name that exists', async () => {
    open('/roles')
    await row('Manager')
    press('Add role')
    await screen.findByRole('dialog', { name: 'Add role' })
    type('Name', 'manager')
    press('Add')
    await screen.findByText('A role of this name exists.')
    type('Name', 'Greeter')
    await choose('Kind', 'Team: offered to every team')
    press('Add')
    within(await row('Greeter')).getByText('Team')
    actAs('u1')
    expect((await rolesApi.all('team')).map((r) => r.name)).toContain('Greeter')
  })

  it('offers no deleting of a built-in role, which keeps its name', async () => {
    open('/roles')
    await row('Manager')
    press('Actions for Administrator')
    await screen.findByRole('menuitem', { name: 'Edit' })
    expect(screen.queryByRole('menuitem', { name: 'Delete' })).toBeNull()
    click(screen.getByRole('menuitem', { name: 'Edit' }))
    await screen.findByRole('heading', { name: 'Administrator' })
    expect((screen.getByLabelText('Name') as HTMLInputElement).disabled).toBe(true)
  })

  it('says why a role in use cannot be deleted', async () => {
    open('/roles')
    await row('Manager')
    press('Actions for Manager')
    click(await screen.findByRole('menuitem', { name: 'Delete' }))
    await answer('Delete')
    await screen.findAllByText('People still have this role. Give them another first.')
  })

  it('shows who has a role, and for a team role in which team', async () => {
    open('/roles/team-admin')
    const holders = within(await screen.findByRole('region', { name: 'Who has it' }))
    await holders.findByRole('link', { name: 'Priya Menon' })
    holders.getByText(/Design/)
  })
})

describe('the permission mapping', () => {
  it('saves what was ticked, and can discard it', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Manager: Delete users' })
    expect(ticked('Manager: Delete users')).toBe(false)
    click(box('Manager: Delete users'))
    screen.getByText('1 unsaved change')
    press('Discard')
    expect(ticked('Manager: Delete users')).toBe(false)

    click(box('Manager: Delete users'))
    click(box('Manager: View settings'))
    screen.getByText('2 unsaved changes')
    press('Save changes')
    await screen.findByText('Saved 1 role.')
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Unsaved changes' })).toBeNull())
    actAs('u1')
    const saved = await rolesApi.get('manager')
    expect(saved.permissions).toContain('platform:users.user.delete')
    expect(saved.permissions).not.toContain('platform:settings.settings.read')
  })

  it('forgets a tick that is put back', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Viewer: Add users' })
    click(box('Viewer: Add users'))
    click(box('Viewer: Add users'))
    expect(screen.queryByRole('region', { name: 'Unsaved changes' })).toBeNull()
  })

  it('never changes a fixed role, and keeps team permissions apart', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Administrator: Delete users' })
    expect(disabled('Administrator: Delete users')).toBe(true)
    expect(screen.queryByRole('checkbox', { name: /: Invite members$/ })).toBeNull()
  })

  it('changes the team roles every team shares', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Manager: Delete users' })
    click(screen.getByRole('link', { name: 'Team roles' }))
    await screen.findByRole('checkbox', { name: 'Member: Invite members' })
    expect(where()).toBe('/roles/permissions?scope=team')
    expect(screen.queryByRole('checkbox', { name: /: Delete users$/ })).toBeNull()
    expect(disabled('Team Owner: Invite members')).toBe(true)
    expect(disabled('Member: Transfer ownership')).toBe(true)
    click(box('Member: Invite members'))
    press('Save changes')
    await screen.findByText('Saved 1 role.')
    actAs('u1')
    expect((await rolesApi.get('team-member')).permissions).toContain('team:members.member.invite')
  })

  it('lets nobody change their own role, or give what they lack', async () => {
    actAs('u1')
    const before = (await rolesApi.get('manager')).permissions
    await rolesApi.setPermissions('manager', [...before, 'platform:authorization.role.update'])
    open('/roles/permissions', 'manager')
    await screen.findByRole('checkbox', { name: 'Manager: View users' })
    expect(disabled('Manager: View users')).toBe(true)
    expect(disabled('Viewer: Delete users')).toBe(true)
    expect(disabled('Viewer: Add users')).toBe(false)
  })

  it('is read-only without the permission', async () => {
    open('/roles/permissions', 'manager')
    await screen.findByText('You can look at the mapping, not change it.')
    expect(disabled('Viewer: Add users')).toBe(true)
  })
})

describe('the page for a new role', () => {
  it('makes a role and opens it', async () => {
    open('/roles/new')
    await screen.findByRole('heading', { name: 'Add role' })
    type('Name', '  ')
    press('Add role')
    await screen.findByText('Enter a name.')
    type('Name', 'Auditor')
    press('Add role')
    await screen.findByText('Added the role Auditor.')
    await screen.findByRole('heading', { name: 'Auditor' })
    expect(where()).toMatch(/^\/roles\/.+/)
  })
})
