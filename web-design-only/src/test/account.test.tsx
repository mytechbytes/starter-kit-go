// One's own profile, and the account settings.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { authApi, profileApi, settingsApi, usersApi } from '@/api'
import { setTransport, token } from '@/api/client'
import { demoServer } from '@/api/mock/server'

import { answer, choose, click, open, press, type, where } from './render'

const part = (name: string) => within(screen.getByRole('region', { name }))
const group = (name: string) => within(screen.getByRole('group', { name }))
const dialog = () => within(screen.getByRole('dialog'))
const heading = (name: string) => screen.findByRole('heading', { name })
const signInAs = (email: string, password = 'Demo@12345') => authApi.signIn({ email, password })

describe('the profile', () => {
  it('shows who you are at the side', async () => {
    open('/profile')
    await heading('Sam Taylor')
    screen.getByText('#EMP-10001')
    const side = within(screen.getByRole('complementary', { name: 'About you' }))
    side.getByText('+1 555 0101')
    side.getByText('390 Market Street, Suite 200')
    side.getByText('Sep 26, 1988')
    side.getByText('Jan 05, 2023')
  })

  it('shows jobs, activity and pay on the overview, the newest first', async () => {
    open('/profile')
    const jobs = await screen.findByRole('region', { name: 'Job information' })
    await within(jobs).findByText('Leadership')
    expect(within(jobs).getAllByRole('row')).toHaveLength(5)
    await part('Activity').findByText('Nov 28, 2026')
    expect(part('Activity').getAllByRole('listitem')).toHaveLength(3)
    await part('Compensation').findByText('8,620.00 USD per month')
    expect(part('Compensation').getAllByRole('listitem')).toHaveLength(3)
  })

  it('opens everything on its own tab', async () => {
    open('/profile')
    click(await screen.findByRole('link', { name: 'View all: Compensation' }))
    await waitFor(() => expect(part('Compensation').getAllByRole('listitem')).toHaveLength(4))
    expect(where()).toBe('/profile?tab=compensation')
    expect(screen.getByRole('link', { name: 'Compensation' }).getAttribute('aria-current')).toBe('page')
    expect(screen.queryByRole('region', { name: 'Job information' })).toBeNull()
    click(screen.getByRole('link', { name: 'Access' }))
    expect(part('Access').getByText('Users').closest('li')?.textContent).toContain('View, Create, Update, Delete')
  })

  it('leads from the Edit button to the profile form', async () => {
    open('/profile')
    click(await screen.findByRole('link', { name: 'Edit profile' }))
    await screen.findByRole('region', { name: 'My profile' })
    expect(where()).toBe('/settings/profile')
  })

  it('adds, changes and removes job information', async () => {
    open('/profile?tab=job')
    await screen.findByText('Leadership')
    // Messages in the corner are dialogs too, so ask for the form by its name.
    const form = () => screen.queryByRole('dialog', { name: /job information/ })
    press('Add info')
    await screen.findByRole('dialog', { name: /job information/ })
    press('Add')
    await screen.findByText('Enter a department.')
    for (const [label, value] of [['Department', 'Design'], ['Division', 'Brand'], ['Manager', 'Mina'], ['Hire date', '2026-03-01'], ['Location', 'Pune']]) type(label, value)
    press('Add')
    await screen.findByText('Design')

    await waitFor(() => expect(form()).toBeNull())
    press('Actions for Design, Brand')
    click(await screen.findByRole('menuitem', { name: 'Edit' }))
    await screen.findByRole('dialog', { name: /job information/ })
    type('Location', 'Delhi')
    press('Save')
    await screen.findByText('Delhi')

    await waitFor(() => expect(form()).toBeNull())
    press('Actions for Design, Brand')
    click(await screen.findByRole('menuitem', { name: 'Delete' }))
    await answer('Delete')
    await waitFor(() => expect(screen.queryByText('Delhi')).toBeNull())
  })

  it('lets someone who cannot edit users only read it', async () => {
    open('/profile', 'viewer')
    await screen.findByText('No job information yet.')
    expect(screen.queryByRole('button', { name: 'Add info' })).toBeNull()
    token.set('demo.u3')
    await expect(profileApi.addJob({ department: 'A', division: 'B', manager: 'C', startDate: '2026-01-01', location: 'D' })).rejects.toMatchObject({ status: 403 })
  })
})

describe('account settings', () => {
  it('starts on your profile, a form that saves what changed', async () => {
    open('/settings', 'viewer')
    const phone = (await screen.findByLabelText('Phone')) as HTMLInputElement
    expect(where()).toBe('/settings/profile')
    const save = () => screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
    expect(save().disabled).toBe(true)
    expect((screen.getByLabelText('Email') as HTMLInputElement).readOnly).toBe(true)

    type('Phone', '+91 90000 00000')
    type('City', 'Pune')
    await waitFor(() => expect(save().disabled).toBe(false))
    press('Discard changes')
    await waitFor(() => expect(phone.value).toBe(''))

    type('Phone', '+91 90000 00000')
    type('City', 'Pune')
    press('Save changes')
    await screen.findByText('Your profile is saved.')
    await waitFor(() => expect(save().disabled).toBe(true))
    expect(phone.value).toBe('+91 90000 00000')
    token.set('demo.u3')
    expect(await profileApi.get()).toMatchObject({ city: 'Pune', user: { name: 'Leo Martins', phone: '+91 90000 00000' } })
  })

  it('checks the profile, showing each problem at its input', async () => {
    open('/settings/profile', 'viewer')
    await screen.findByLabelText('Name')
    type('Name', ' ')
    type('Date of birth', '2999-01-01')
    press('Save changes')
    await screen.findByText('Enter your name.')
    type('Name', 'Leo')
    press('Save changes')
    await screen.findByText('Enter a date in the past.') // the server's rule
    expect(screen.getByLabelText('Date of birth').getAttribute('aria-invalid')).toBe('true')
  })

  it('shows the workspace section only to those who may see it', async () => {
    open('/settings/security', 'viewer')
    await heading('Security')
    const sections = within(screen.getByRole('navigation', { name: 'Settings sections' }))
    expect(sections.getAllByRole('link').map((l) => l.textContent)).toEqual([
      'My profile', 'Security', 'Teams', 'Team members', 'Notifications', 'Billing', 'Data export', 'Delete account',
    ])
    expect(sections.getByRole('link', { name: 'Security' }).getAttribute('aria-current')).toBe('page')
  })

  it('marks what is design only, which changes and sends nothing', async () => {
    const sent = vi.fn(demoServer)
    setTransport(sent)
    open('/settings/security', 'viewer')
    await heading('Security')
    for (const name of ['2-step verification', 'Restricted members']) group(name).getByText('Design only')
    expect(group('Password').queryByText('Design only')).toBeNull()
    group('Email address').getByText('Unverified (design only)')
    expect(group('Email address').queryByText('Design only')).toBeNull()
    group('Restricted members').getByText('None')

    const twoStep = screen.getByRole('switch', { name: '2-step verification' })
    click(twoStep)
    await screen.findByText('This is design only: nothing is connected to it yet.')
    expect(twoStep.getAttribute('aria-checked')).toBe('false')

    for (const [section, control] of [['Teams', 'Create team'], ['Team members', 'Invite member'], ['Billing', 'Change plan']]) {
      click(screen.getByRole('link', { name: section }))
      const panel = await screen.findByRole('region', { name: section })
      within(panel).getByText('Design only')
      click(within(panel).getByRole('button', { name: control }))
    }
    expect(sent.mock.calls.filter(([request]) => request.method !== 'GET')).toEqual([])
  })

  it('changes the email, after the password', async () => {
    open('/settings/security', 'viewer')
    await heading('Security')
    press('Edit email address')
    await screen.findByRole('dialog')
    type('New email', 'admin@example.com')
    type('Current password', 'Demo@12345')
    press('Save')
    await screen.findByText('This email is already in use.')
    type('New email', 'leo@example.com')
    type('Current password', 'wrong')
    press('Save')
    await screen.findByText('This is not your current password.')
    type('Current password', 'Demo@12345')
    press('Save')
    await waitFor(() => expect(group('Email address').getByText('leo@example.com')).toBeTruthy())
    await expect(signInAs('leo@example.com')).resolves.toBeTruthy()
  })

  it('changes the password', async () => {
    open('/settings/security', 'viewer')
    await heading('Security')
    press('Change password')
    await screen.findByRole('dialog')
    type('Current password', 'Demo@12345')
    type('New password', 'a new password')
    type('New password again', 'a new password')
    click(dialog().getByRole('button', { name: 'Change password' }))
    await screen.findByText('Your password is changed.')
    await expect(signInAs('viewer@example.com', 'a new password')).resolves.toBeTruthy()
  })

  it('deactivates the account and signs out', async () => {
    open('/settings/security', 'viewer')
    await heading('Security')
    press('Deactivate')
    await screen.findByRole('dialog')
    type('Current password', 'Demo@12345')
    click(dialog().getByRole('button', { name: 'Deactivate' }))
    await screen.findByText('Your account is deactivated.')
    expect(where()).toBe('/sign-in')
    await expect(signInAs('viewer@example.com')).rejects.toMatchObject({ status: 403 })
  })

  it('deletes the account only with the password', async () => {
    open('/settings/security', 'viewer')
    click(await screen.findByRole('link', { name: 'Go to delete account' }))
    click(await screen.findByRole('button', { name: 'Delete my account' }))
    await screen.findByRole('dialog')
    press('Delete account')
    await screen.findByText('Enter your current password.')
    type('Current password', 'Demo@12345')
    press('Delete account')
    await screen.findByText('Your account is deleted.')
    await expect(signInAs('viewer@example.com')).rejects.toMatchObject({ status: 401 })
    token.set('demo.u1')
    await expect(usersApi.get('u3')).rejects.toMatchObject({ status: 404 })
  })

  it('keeps one administrator', async () => {
    token.set('demo.u1')
    await expect(profileApi.remove('Demo@12345')).rejects.toMatchObject({ status: 409 })
    await expect(profileApi.deactivate('Demo@12345')).rejects.toMatchObject({ status: 409 })
  })

  it('saves your notification choices as you make them', async () => {
    open('/settings/notifications', 'viewer')
    const weekly = await screen.findByRole('switch', { name: 'Weekly summary' })
    expect(weekly.getAttribute('aria-checked')).toBe('false')
    click(weekly)
    await waitFor(async () => {
      token.set('demo.u3')
      expect((await profileApi.preferences()).weeklySummary).toBe(true)
    })
    expect(screen.getByRole('switch', { name: 'Weekly summary' }).getAttribute('aria-checked')).toBe('true')
  })

  it('changes the workspace, showing a refusal in the dialog', async () => {
    open('/settings/workspace')
    await screen.findByRole('group', { name: 'Workspace name' })
    press('Edit automatic sign-out')
    await screen.findByRole('dialog', { name: /^Edit / })
    type('Automatic sign-out', '2')
    press('Save')
    await screen.findByText('Enter 5 to 1440 minutes.')
    type('Automatic sign-out', '30')
    press('Save')
    await waitFor(() => expect(group('Automatic sign-out').getByText('30 minutes')).toBeTruthy())
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Edit automatic sign-out' })).toBeNull())
    press('Edit language')
    await screen.findByRole('dialog', { name: /^Edit / })
    await choose('Language', 'Hindi')
    press('Save')
    await waitFor(() => expect(group('Language').getByText('Hindi')).toBeTruthy())
    expect(await settingsApi.get()).toMatchObject({ sessionTimeoutMinutes: 30, language: 'hi' })
  })

  it('leaves the workspace read-only without the permission', async () => {
    open('/settings/workspace', 'manager')
    await screen.findByRole('group', { name: 'Workspace name' })
    expect(screen.queryByRole('button', { name: /^Edit/ })).toBeNull()
    expect(screen.getByRole('switch', { name: 'Allow registration' }).getAttribute('aria-disabled')).toBe('true')
  })

  it('downloads your data', async () => {
    const made: Blob[] = []
    URL.createObjectURL = vi.fn((blob: Blob) => (made.push(blob), 'blob:mine'))
    URL.revokeObjectURL = vi.fn()
    const clicked = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    open('/settings/export', 'viewer')
    fireEvent.click(await screen.findByRole('button', { name: 'Download' }))
    await waitFor(() => expect(clicked).toHaveBeenCalledOnce())
    const data = JSON.parse(await made[0].text())
    expect(data.user.email).toBe('viewer@example.com')
    expect(Object.keys(data)).toEqual(expect.arrayContaining(['jobs', 'compensation', 'activity', 'preferences']))
    expect(JSON.stringify(data)).not.toContain('Demo@12345')
    clicked.mockRestore()
  })
})
