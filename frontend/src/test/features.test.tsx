// Feature flags: switching them, and what the screens stop offering while one is off.
import { cleanup, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { rolesApi } from '@/api'

import { switches } from './fake-api/features'
import { actAs } from './fake-api/server'
import { answer, click, open, press, type } from './render'

const off = (key: string) => {
  switches.flags.find((f) => f.key === key)!.enabled = false
}
const flag = (name: string) => screen.findByRole('switch', { name })
const isOn = (element: HTMLElement) => element.getAttribute('aria-checked') === 'true'
const dialog = async (name: string) => within(await screen.findByRole('dialog', { name }))

describe('feature flags', () => {
  it('are added, switched, renamed and deleted', async () => {
    open('/admin/features')
    await flag('Creating teams')
    screen.getByText('No flags added yet.')
    press('Add flag')
    await dialog('Add flag')
    type('Key', 'Not A Key')
    type('Name', 'New checkout')
    click((await dialog('Add flag')).getByRole('button', { name: 'Add' }))
    await screen.findByText(/^Use 2 to 60 small letters/)
    type('Key', 'checkout.new')
    click((await dialog('Add flag')).getByRole('button', { name: 'Add' }))
    await screen.findByText('Added New checkout.')
    const added = await flag('New checkout')
    expect(isOn(added)).toBe(false)
    click(added)
    await screen.findByText('New checkout is on.')

    press('Rename New checkout')
    await dialog('Rename New checkout')
    type('Name', 'Checkout')
    click((await dialog('Rename New checkout')).getByRole('button', { name: 'Save' }))
    await screen.findByText('The flag is saved.')
    await flag('Checkout')
    press('Delete Checkout')
    await answer('Delete')
    await screen.findByText('No flags added yet.')
  })

  it('are only looked at without the permission to switch', async () => {
    actAs('u1')
    const manager = await rolesApi.get('manager')
    await rolesApi.setPermissions('manager', [...manager.permissions, 'platform:features.flag.read'])
    open('/admin/features', 'manager')
    const billing = await flag('Creating teams')
    expect(billing.getAttribute('aria-disabled')).toBe('true')
    screen.getByText('You can look at these flags, not switch them.')
    expect(screen.queryByRole('button', { name: 'Add flag' })).toBeNull()
  })

  it('are closed to everyone else', async () => {
    open('/admin/features', 'manager')
    await screen.findByText('You cannot open this page')
  })
})

describe('creating teams while it is off', () => {
  it('is not offered', async () => {
    open('/settings/teams', 'viewer')
    await screen.findByRole('button', { name: 'Create team' })
    cleanup()
    off('team_creation')
    open('/settings/teams', 'viewer')
    await screen.findByRole('group', { name: 'Design' })
    expect(screen.queryByRole('button', { name: 'Create team' })).toBeNull()
  })
})
