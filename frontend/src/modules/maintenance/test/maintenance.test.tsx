// Maintenance mode: switched on with a notice by those who may, and told to everyone.
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { answer, click, open, press } from '@/test/render'

import { kept } from './fake'

const inDialog = (button: string, role: 'dialog' | 'alertdialog' = 'dialog') => answer(button, role)
// By any labelled field: the notice is written in a box of several lines.
const type = (label: string | RegExp, value: string) => fireEvent.change(screen.getByLabelText(label), { target: { value } })

describe('maintenance mode', () => {
  const notice = () => screen.queryByText('Moving house.')

  it('is switched on with a notice, and off again', async () => {
    open('/admin/maintenance')
    click(await screen.findByRole('button', { name: 'Switch on' }))
    await screen.findByRole('dialog')
    type('Notice in English', 'Moving house.')
    type('Expected to be over', '2001-01-01T10:00')
    await inDialog('Switch on')
    await screen.findByText('Choose a time still to come.')
    type('Expected to be over', '2099-01-01T10:00')
    await inDialog('Switch on')
    await screen.findByText('Maintenance mode is on.')
    await waitFor(() => expect(notice()).not.toBeNull())
    screen.getByText(/^Expected to be over by .*2099/, { selector: 'p' })
    screen.getByText('You can still make changes.')
    press('Switch off')
    await inDialog('Switch off', 'alertdialog')
    await screen.findByText('Maintenance mode is off.')
    await waitFor(() => expect(notice()).toBeNull())
  })

  it('tells people who sign in, and those who look around, in their own words', async () => {
    kept.maintenance = { ...kept.maintenance, enabled: true }
    open('/sign-in', null)
    await screen.findByText('The application is being maintained. You can look, but nothing can be changed for now.')
    expect(screen.queryByText('You can still make changes.')).toBeNull()
  })

  it('shows inside the application to those it stops', async () => {
    kept.maintenance = { ...kept.maintenance, enabled: true, messages: { en: 'Moving house.' } }
    open('/settings', 'viewer')
    await screen.findByText('Moving house.')
    expect(screen.queryByText('You can still make changes.')).toBeNull()
  })

  it('is switched only by those who may', async () => {
    open('/admin/maintenance', 'manager')
    await screen.findByText('You cannot open this page')
  })
})
