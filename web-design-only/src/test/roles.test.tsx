// Roles and what they may do.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { rolesApi } from '@/api'
import { token } from '@/api/client'

import { answer, click, open, press, type, where } from './render'

const box = (name: string) => screen.getByRole('checkbox', { name })
const ticked = (name: string) => box(name).getAttribute('aria-checked') === 'true'

describe('roles', () => {
  it('lists them with their size', async () => {
    open('/roles')
    const manager = (await screen.findByRole('link', { name: 'Manager' })).closest('tr')!
    within(manager).getByText('6 permissions')
    within(manager).getByText('Custom')
  })

  it('adds one, refusing a name that exists', async () => {
    open('/roles')
    await screen.findByRole('link', { name: 'Manager' })
    press('Add role')
    await screen.findByRole('dialog')
    type('Name', 'manager')
    press('Add')
    await screen.findByText('A role with this name already exists.')
    type('Name', 'Auditor')
    press('Add')
    await screen.findByRole('link', { name: 'Auditor' })
  })

  it('does not delete a role that users still have, and offers none for a built-in one', async () => {
    open('/roles')
    await screen.findByRole('link', { name: 'Manager' })
    press('Actions for Administrator')
    await screen.findByRole('menuitem', { name: 'Edit' })
    expect(screen.queryByRole('menuitem', { name: 'Delete' })).toBeNull()
    click(screen.getByRole('menuitem', { name: 'Edit' }))
    await screen.findByRole('heading', { name: 'Administrator' })
    expect((screen.getByLabelText('Name') as HTMLInputElement).disabled).toBe(true)
  })

  it('says why a role in use cannot be deleted', async () => {
    open('/roles')
    await screen.findByRole('link', { name: 'Manager' })
    press('Actions for Manager')
    click(await screen.findByRole('menuitem', { name: 'Delete' }))
    await answer('Delete')
    await screen.findAllByText('Users still have this role. Give them another one first.')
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
    token.set('demo.u1')
    const saved = await rolesApi.get('manager')
    expect(saved.permissions).toContain('users.delete')
    expect(saved.permissions).not.toContain('settings.view')
  })

  it('forgets a tick that is put back', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Viewer: Add users' })
    click(box('Viewer: Add users'))
    click(box('Viewer: Add users'))
    expect(screen.queryByRole('region', { name: 'Unsaved changes' })).toBeNull()
  })

  it('never changes the administrator', async () => {
    open('/roles/permissions')
    await screen.findByRole('checkbox', { name: 'Administrator: Delete users' })
    expect(box('Administrator: Delete users').getAttribute('aria-disabled')).toBe('true')
  })

  it('changes the menu at once when your own access changes', async () => {
    token.set('demo.u1')
    await rolesApi.setPermissions('manager', ['dashboard.view', 'users.view', 'roles.view', 'roles.update'])
    open('/roles/permissions', 'manager')
    await screen.findByRole('checkbox', { name: 'Manager: View roles' })
    // Only permissions you hold yourself can be changed.
    expect(box('Viewer: Delete users').getAttribute('aria-disabled')).toBe('true')
    click(box('Manager: View roles'))
    press('Save changes')
    await screen.findByText('You cannot open this page')
    expect(where()).toBe('/roles/permissions')
  })

  it('is read-only without the permission', async () => {
    open('/roles/permissions', 'manager')
    await screen.findByText('You can look at the mapping, not change it.')
    expect(box('Viewer: Add users').getAttribute('aria-disabled')).toBe('true')
  })
})
