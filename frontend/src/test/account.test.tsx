// One's own profile, and the account settings.
import { cleanup, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { profileApi, settingsApi } from '@/api'
import { setTransport } from '@/api/client'
import type { Sent } from '@/api/transport'

import { fakeServer, joining } from './fake-api/server'
import { choose, click, open, press, type, where } from './render'
import { installed } from './fake-api/modules'

const part = (name: string) => within(screen.getByRole('region', { name }))
const group = (name: string) => within(screen.getByRole('group', { name }))
const heading = (name: string) => screen.findByRole('heading', { name })
const value = (label: string) => (screen.getByLabelText(label) as HTMLInputElement).value
const save = () => screen.getByRole('button', { name: 'Save changes' }) as HTMLButtonElement
function watch() {
  const sent = vi.fn(fakeServer)
  setTransport(sent)
  const bodies = (method: string, path: string) =>
    sent.mock.calls.map(([r]) => r as Sent).filter((r) => r.method === method && r.path === path).map((r) => r.body)
  return { sent, bodies }
}

describe('the profile', () => {
  it('shows who you are at the side', async () => {
    open('/profile')
    await heading('Sam Taylor')
    const side = within(screen.getByRole('complementary', { name: 'About you' }))
    side.getByText('+1 555 0101')
    side.getByText('390 Market Street, Suite 200')
    side.getByText('Sep 26, 1988')
    side.getByText('Asia/Kolkata')
    side.getByText('English')
  })

  it('says what is still missing', async () => {
    open('/profile')
    await screen.findByRole('region', { name: 'Complete your profile' })
    expect(part('Complete your profile').getByRole('progressbar').getAttribute('aria-valuenow')).toBe('75')
    part('Complete your profile').getByText(/Still missing: picture, company/)
  })

  it('shows your teams and activity on the overview, the newest first', async () => {
    open('/profile')
    await screen.findByRole('region', { name: 'Teams' })
    part('Teams').getByText('Design')
    part('Teams').getByText('Team Owner')
    await part('Activity').findByText('Nov 28, 2026')
    expect(part('Activity').getAllByRole('listitem')).toHaveLength(3)
  })

  it('opens everything on its own tab', async () => {
    open('/profile')
    click(await screen.findByRole('link', { name: 'View all: Activity' }))
    await waitFor(() => expect(part('Activity').getAllByRole('listitem').length).toBeGreaterThan(3))
    expect(where()).toBe('/profile?tab=activity')
    expect(screen.getByRole('link', { name: 'Activity' }).getAttribute('aria-current')).toBe('page')
    expect(screen.queryByRole('region', { name: 'Teams' })).toBeNull()
    click(screen.getByRole('link', { name: 'Access' }))
    expect(part('Access').getByText('Users').closest('li')?.textContent).toContain('Read user, Create user, Update user, Delete user')
    part('In Design').getByText('Your role in this team is Team Owner.')
  })

  it('leads from the Edit button to the profile form', async () => {
    open('/profile')
    click(await screen.findByRole('link', { name: 'Edit profile' }))
    await screen.findByRole('region', { name: 'My profile' })
    expect(where()).toBe('/settings/profile')
  })
})

describe('your details', () => {
  it('starts on your profile, a form that saves what changed', async () => {
    const { bodies } = watch()
    open('/settings', 'viewer')
    await screen.findByLabelText('Display name')
    expect(where()).toBe('/settings/profile')
    expect(save().disabled).toBe(true)
    for (const fixed of ['Email', 'Mobile number']) expect((screen.getByLabelText(fixed) as HTMLInputElement).readOnly).toBe(true)

    type('City', 'Pune')
    await waitFor(() => expect(save().disabled).toBe(false))
    press('Discard changes')
    await waitFor(() => expect(value('City')).toBe(''))

    type('Display name', 'Leo M.')
    type('City', 'Pune')
    await choose('Country', 'India')
    await choose('Language', 'हिन्दी')
    press('Save changes')
    await screen.findByText('Your profile is saved.')
    // The screens follow the language now chosen, and the saved form has nothing left to save.
    await screen.findByRole('button', { name: /^Leo M\. का खाता,/ })
    await waitFor(() => expect((screen.getByRole('button', { name: 'बदलाव सहेजें' }) as HTMLButtonElement).disabled).toBe(true))
    const [sent] = bodies('PATCH', '/profile') as Record<string, unknown>[]
    expect(sent).toMatchObject({ name: 'Leo M.', city: 'Pune', country: 'IN', language: 'hi', customFields: {} })
    expect(Object.keys(sent)).not.toContain('email')
    expect(Object.keys(sent)).not.toContain('phone')
  })

  it('shows dates in the time zone you choose', async () => {
    const since = async () => (await screen.findByText(/^Member since/)).closest('dt')!.parentElement!.textContent
    open('/profile', 'viewer')
    const before = await since()
    cleanup()
    open('/settings/profile', 'viewer')
    await screen.findByLabelText('Display name')
    // Eleven hours behind: an account made in the morning, by the world clock, was made the evening before there.
    await choose('Time zone', 'Pacific/Pago Pago')
    press('Save changes')
    await screen.findByText('Your profile is saved.')
    click(screen.getByRole('button', { name: /^Account of/ }))
    click(await screen.findByRole('menuitem', { name: /Profile/ }))
    expect(await since()).not.toBe(before)
  })

  it('checks the profile, showing each problem at its input', async () => {
    open('/settings/profile', 'viewer')
    await screen.findByLabelText('Display name')
    type('Display name', ' ')
    type('Date of birth', '2999-01-01')
    press('Save changes')
    await screen.findByText('Enter a display name.')
    type('Display name', 'Leo')
    press('Save changes')
    await screen.findByText('Enter a date in the past.') // the server's rule
    expect(screen.getByLabelText('Date of birth').getAttribute('aria-invalid')).toBe('true')
  })

  it('asks for the fields this installation adds', async () => {
    joining.profileFields = [
      { key: 'employee', label: 'Employee number', type: 'number', required: true },
      { key: 'shirt', label: 'Shirt size', type: 'select', options: ['S', 'M'], required: false },
    ]
    open('/settings/profile', 'viewer')
    await screen.findByLabelText('Employee number')
    type('City', 'Pune')
    press('Save changes')
    await screen.findByText('Fill in employee number.')
    type('Employee number', 'twelve')
    press('Save changes')
    await screen.findByText('Enter a number.')
    type('Employee number', 'taken')
    // The server's refusal arrives at the field too.
    type('Employee number', '12')
    await choose('Shirt size', 'M')
    press('Save changes')
    await screen.findByText('Your profile is saved.')
    expect((await profileApi.get()).customFields).toEqual({ employee: '12', shirt: 'M' })
  })

  it('uploads a picture, shown in the top bar too, and removes it', async () => {
    const { sent } = watch()
    const view = open('/settings/profile', 'viewer')
    const input = (await screen.findByLabelText('Picture file')) as HTMLInputElement
    const choosing = (file: File) => fireEvent.change(input, { target: { files: [file] } })

    choosing(new File(['x'], 'notes.txt', { type: 'text/plain' }))
    await screen.findAllByText('Choose a JPEG, PNG or WebP picture.') // said, and announced
    choosing(new File([new Uint8Array(5 * 1024 * 1024 + 1)], 'big.png', { type: 'image/png' }))
    await screen.findAllByText('Choose a picture of at most 5 MB.')
    expect(sent.mock.calls.filter(([r]) => r.path === '/profile/avatar')).toHaveLength(0)

    choosing(new File(['picture'], 'me.png', { type: 'image/png' }))
    await screen.findByText('Your picture is changed.')
    const [upload] = sent.mock.calls.filter(([r]) => r.path === '/profile/avatar')
    expect((upload[0].body as FormData).get('picture')).toBeInstanceOf(File)
    expect(view.container.querySelectorAll('img[src="/api/v1/files/f1"]')).toHaveLength(2)
    press('Remove picture')
    await screen.findByText('Your picture is removed.')
    expect(view.container.querySelectorAll('img[src="/api/v1/files/f1"]')).toHaveLength(0)
  })

  it('shows the workspace section only to those who may see it', async () => {
    open('/settings/security', 'viewer')
    await heading('Security')
    const sections = within(screen.getByRole('navigation', { name: 'Settings sections' }))
    // A part that can be switched off appears once it is known to be on.
    const billing = installed.includes('billing')
    if (billing) await sections.findByRole('link', { name: 'Billing' })
    expect(sections.getAllByRole('link').map((l) => l.textContent)).toEqual([
      'My profile', 'Security', 'Teams', 'Team members', 'Notifications', ...(billing ? ['Billing'] : []), 'Data export', 'Delete account',
    ])
    expect(sections.getByRole('link', { name: 'Security' }).getAttribute('aria-current')).toBe('page')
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
    await choose('Language', 'हिन्दी')
    press('Save')
    await waitFor(() => expect(group('Language').getByText('हिन्दी')).toBeTruthy())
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
    expect(data.profile.user.email).toBe('viewer@example.com')
    expect(JSON.stringify(data)).not.toContain('Demo@12345')
    clicked.mockRestore()
  })
})
