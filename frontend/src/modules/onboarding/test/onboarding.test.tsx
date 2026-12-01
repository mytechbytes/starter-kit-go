// The first-run checklists on the pages they appear on.
import { screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { click, open, where } from '@/test/render'

const list = (name: string) => within(screen.getByRole('region', { name }))

describe('first-run checklists', () => {
  it('shows what is left on the dashboard, leads to it, and can be put away', async () => {
    open('/')
    await screen.findByRole('region', { name: 'Getting started' })
    list('Getting started').getByText('1 of 3 done')
    // What is done is not a link to anywhere.
    expect(list('Getting started').queryByRole('link', { name: 'Create a team, or join one' })).toBeNull()
    expect(list('Getting started').getByRole('link', { name: 'Complete your profile' }).getAttribute('href')).toBe('/settings/profile')

    click(list('Getting started').getByRole('button', { name: 'Hide' }))
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Getting started' })).toBeNull())
  })

  it('appears on the profile of someone without a dashboard', async () => {
    open('/', 'viewer')
    await screen.findByRole('region', { name: 'Getting started' })
    click(list('Getting started').getByRole('link', { name: 'Protect your account with two-step verification or a passkey' }))
    await waitFor(() => expect(where()).toBe('/settings/security'))
  })

  it('lists a team’s steps for those who may take them', async () => {
    open('/teams/t1')
    await screen.findByRole('region', { name: 'Set up your team' })
    list('Set up your team').getByRole('link', { name: 'Add a logo' })
  })
})
