// Announcements: written by administrators, shown to their readers until put away.
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { actAs } from '@/test/fake-api/server'
import { act, answer, click, open, press, row } from '@/test/render'

import { announcementsApi } from '../api'

const inDialog = (button: string, role: 'dialog' | 'alertdialog' = 'dialog') => answer(button, role)
// By any labelled field: the text is written in a box of several lines.
const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })

describe('announcements', () => {
  const shown = (title: string) => screen.queryByRole('region', { name: title })

  it('are published, shown to their readers, changed and removed', async () => {
    open('/admin/announcements')
    await screen.findByText('No announcements yet')
    press('New announcement')
    await screen.findByRole('dialog')
    await inDialog('Publish')
    await screen.findByText('Enter a title.')
    type('Title in English', 'New menu')
    type('Text in English', 'Look at the side.')
    type(/^Title in हिन्दी/, 'नया मेनू')
    await inDialog('Publish')
    await screen.findByText('Enter the text.')
    type(/^Text in हिन्दी/, 'किनारे देखें।')
    await inDialog('Publish')
    await screen.findByText('The announcement is published.')
    await waitFor(() => expect(shown('New menu')).not.toBeNull())
    await row('Showing')

    await act('New menu', 'Edit')
    const dialog = await screen.findByRole('dialog', { name: 'Change the announcement' })
    type('Title in English', 'A new menu')
    click(within(dialog).getByRole('button', { name: 'Save' }))
    await screen.findByText('The announcement is saved.')
    await waitFor(() => expect(shown('A new menu')).not.toBeNull())

    press('Dismiss A new menu')
    await waitFor(() => expect(shown('A new menu')).toBeNull())
    await act('A new menu', 'Remove')
    await inDialog('Remove', 'alertdialog')
    await screen.findByText('No announcements yet')
  })

  it('reach only the role they are for', async () => {
    const draft = { level: 'info' as const, startsAt: null, endsAt: null }
    actAs('u1')
    await announcementsApi.publish({ ...draft, roleId: 'manager', texts: { en: { title: 'For managers', body: 'Read.' } } })
    await announcementsApi.publish({ ...draft, roleId: null, texts: { en: { title: 'For all', body: 'Read.' } } })
    open('/settings', 'viewer')
    await screen.findByRole('region', { name: 'For all' })
    expect(shown('For managers')).toBeNull()
  })

  it('are written only by those who may', async () => {
    open('/admin/announcements', 'manager')
    await screen.findByText('You cannot open this page')
  })
})
